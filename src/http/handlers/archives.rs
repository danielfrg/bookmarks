use laravel::prelude::*;

use crate::actions::archives;
use crate::http::handlers::bookmarks::ListQuery;
use crate::http::requests::ArchiveUpload;
use crate::models::{Archive, Bookmark};
use crate::services::archive_files;

/// Serves an archive inline, in a sandbox: the saved page must not act as this site.
pub async fn show(archive: Archive) -> laravel::Result<Response> {
    let policy = match archive.content_type.as_str() {
        "text/html" | "application/xhtml+xml" => "sandbox allow-scripts",
        "application/pdf" => "default-src 'none'; object-src 'self'",
        _ => "default-src 'none'; sandbox",
    };

    Ok(file_response(&archive)
        .await?
        .with_header("content-security-policy", policy))
}

pub async fn store(
    bookmark: Bookmark,
    Query(query): Query<ListQuery>,
    Valid(input): Valid<ArchiveUpload>,
) -> laravel::Result<Redirect> {
    archives::add(&bookmark, input.into_archive().await?).await?;

    Ok(query.redirect())
}

pub async fn destroy(archive: Archive, Query(query): Query<ListQuery>) -> laravel::Result<Redirect> {
    archives::delete(archive).await?;

    Ok(query.redirect())
}

/// The archive's decompressed contents with its type; 404 when the file is gone.
pub async fn file_response(archive: &Archive) -> laravel::Result<Response> {
    let contents = archive_files::read(&archive.file_name).await?.or_abort(404)?;
    let content_type = match archive.content_type.as_str() {
        "text/html" => "text/html; charset=utf-8",
        other => other,
    };

    Ok(contents.into_response().with_headers([
        ("content-type", content_type),
        ("x-content-type-options", "nosniff"),
        ("cache-control", "private, max-age=3600"),
    ]))
}
