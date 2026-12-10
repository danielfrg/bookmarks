//! Favicons and preview images: plain files in a directory, served as untrusted content.

use std::path::Path;

use laravel::prelude::*;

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
