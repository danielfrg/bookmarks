//! Favicons and preview images: plain files in a directory, served as untrusted content.

use std::path::Path;

use laravel::prelude::*;
use sha2::{Digest, Sha256};

use crate::services::fetch::Fetcher;

const MAX_IMAGE_BYTES: usize = 5 << 20;

/// Serves `name` from `directory`. Anything but a plain file name, or a missing file, is a 404.
pub async fn serve(directory: &Path, name: &str) -> laravel::Result<Response> {
    let is_plain = !name.starts_with('.')
        && !name.is_empty()
        && name
            .chars()
            .all(|c| c.is_ascii_alphanumeric() || matches!(c, '.' | '_' | '-'));
    if !is_plain {
        laravel::abort!(404);
    }
    let Ok(contents) = tokio::fs::read(directory.join(name)).await else {
        laravel::abort!(404);
    };

    let content_type = image_type(&contents);

    Ok(contents.into_response().with_headers([
        ("content-type", content_type),
        ("x-content-type-options", "nosniff"),
        (
            "content-security-policy",
            "default-src 'none'; style-src 'unsafe-inline'; sandbox",
        ),
        ("cache-control", "public, max-age=86400"),
    ]))
}

/// The image type from the first bytes; what is not recognized is served as opaque bytes.
pub fn image_type(contents: &[u8]) -> &'static str {
    let head = &contents[..contents.len().min(512)];
    match head {
        [0x89, b'P', b'N', b'G', ..] => "image/png",
        [0xFF, 0xD8, 0xFF, ..] => "image/jpeg",
        [b'G', b'I', b'F', b'8', ..] => "image/gif",
        [0, 0, 1, 0, ..] => "image/x-icon",
        [b'R', b'I', b'F', b'F', _, _, _, _, b'W', b'E', b'B', b'P', ..] => "image/webp",
        _ if String::from_utf8_lossy(head).to_lowercase().contains("<svg") => "image/svg+xml",
        _ => "application/octet-stream",
    }
}

/// Fetches the favicon of `page_url`'s site from `provider` (a template containing `{url}`) into
/// `directory`, and returns the file's name.
pub async fn download_favicon(
    fetcher: &Fetcher,
    provider: &str,
    page_url: &str,
    directory: &Path,
) -> laravel::Result<String> {
    let page = url::Url::parse(page_url).map_err(|_| laravel::Error::msg("the page URL is not valid"))?;
    let host = page
        .host_str()
        .ok_or_else(|| laravel::Error::msg("the page URL has no host"))?
        .to_lowercase();
    let origin = match page.port() {
        Some(port) => format!("{}://{host}:{port}", page.scheme()),
        None => format!("{}://{host}", page.scheme()),
    };
    let encoded: String = url::form_urlencoded::byte_serialize(origin.as_bytes()).collect();

    let image = fetcher
        .get(&provider.replace("{url}", &encoded), MAX_IMAGE_BYTES)
        .await?;
    if !image.is_success() || image.truncated || !image.media_type().starts_with("image/") {
        return Err(laravel::Error::msg("the favicon provider did not return an image"));
    }

    let safe_host: String = host
        .chars()
        .map(|c| {
            if c.is_ascii_lowercase() || c.is_ascii_digit() || matches!(c, '.' | '-') {
                c
            } else {
                '_'
            }
        })
        .collect();
    let name = format!("{safe_host}.png");
    write(directory, &name, &image.body).await?;

    Ok(name)
}

/// Downloads `image_url` into `directory` and returns the file's name, which is the hash of the URL.
pub async fn download_preview(fetcher: &Fetcher, image_url: &str, directory: &Path) -> laravel::Result<String> {
    let image = fetcher.get(image_url, MAX_IMAGE_BYTES).await?;
    if !image.is_success() || image.truncated {
        return Err(laravel::Error::msg("the preview image could not be downloaded"));
    }
    let extension = match image.media_type().as_str() {
        "image/jpeg" => "jpg",
        "image/png" => "png",
        "image/gif" => "gif",
        "image/svg+xml" => "svg",
        "image/webp" => "webp",
        other => return Err(laravel::Error::msg(format!("unsupported image type {other}"))),
    };

    let name = format!("{}.{extension}", hex::encode(Sha256::digest(image_url)));
    write(directory, &name, &image.body).await?;

    Ok(name)
}

/// Deletes an image; a missing file is not an error.
pub async fn remove(directory: &Path, name: &str) {
    let _ = tokio::fs::remove_file(directory.join(name)).await;
}

async fn write(directory: &Path, name: &str, contents: &[u8]) -> laravel::Result<()> {
    tokio::fs::create_dir_all(directory).await?;
    // Two jobs may write the same name at once (a site's favicon), each through its own file...
    let temporary = directory.join(format!(".tmp-{}-{name}", laravel::str::random(8)));
    tokio::fs::write(&temporary, contents).await?;
    tokio::fs::rename(temporary, directory.join(name)).await?;

    Ok(())
}
