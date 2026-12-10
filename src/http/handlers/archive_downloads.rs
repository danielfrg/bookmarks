use laravel::prelude::*;

use crate::http::handlers::archives::file_response;
use crate::models::Archive;

pub async fn show(archive: Archive) -> laravel::Result<Response> {
    let extension = match archive.content_type.as_str() {
        "text/html" | "application/xhtml+xml" => "html",
        "application/pdf" => "pdf",
        _ => "bin",
    };
    let disposition = format!(
        "attachment; filename=\"bookmark-{}-{}.{extension}\"",
        archive.bookmark_id, archive.id
    );

    Ok(file_response(&archive)
        .await?
        .with_header("content-disposition", disposition)
        .with_header("content-security-policy", "default-src 'none'; sandbox"))
}
