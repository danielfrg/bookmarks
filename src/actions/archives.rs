use laravel::errors::Status;
use laravel::model::create;
use laravel::str;

use crate::config::bookmarks::Bookmarks;
use crate::jobs::ExtractReaderText;
use crate::models::{Archive, Bookmark, Source};
use crate::services::archive_files;

/// A new archive file.
pub struct NewArchive {
    pub source: Source,
    /// As the client named it; reduced to its media type here.
    pub content_type: String,
    pub display_name: String,
    pub contents: Vec<u8>,
}

#[derive(Debug, thiserror::Error, Status)]
#[error("The archive exceeds the upload limit of {limit_mb} MB.")]
#[status(413)]
pub struct TooLarge {
    limit_mb: u64,
}

/// Stores the file gzipped on disk, records it, and queues the extraction of its reader text.
pub async fn add(bookmark: &Bookmark, new: NewArchive) -> laravel::Result<Archive> {
    let limits = laravel::config().section::<Bookmarks>().clone();
    if new.contents.len() as u64 > limits.max_upload_bytes() {
        return Err(TooLarge {
            limit_mb: limits.max_upload_mb,
        }
        .into());
    }

    let now = laravel::now();
    let file_name = format!(
        "{}/{}-{}-{}.gz",
        bookmark.id,
        now.timestamp().as_millisecond(),
        new.source.as_str(),
        str::random(6).to_lowercase()
    );
    let file_size = new.contents.len() as i64;
    archive_files::write(&file_name, new.contents).await?;

    let created = create!(Archive {
        bookmark_id: bookmark.id,
        source: new.source,
        content_type: media_type(&new.content_type),
        file_name: &file_name,
        display_name: new.display_name,
        file_size,
        created_at: now,
    })
    .await;

    // A file without a row would never be cleaned up...
    let Ok(archive) = created else {
        archive_files::remove(&file_name).await?;
        return created;
    };

    ExtractReaderText {
        bookmark_id: bookmark.id,
    }
    .dispatch()
    .await?;

    Ok(archive)
}

/// Removes the archive and its file.
pub async fn delete(archive: Archive) -> laravel::Result<()> {
    let (file_name, bookmark_id) = (archive.file_name.clone(), archive.bookmark_id);
    archive.delete().await?;

    archive_files::remove(&file_name).await?;
    archive_files::remove_directory(bookmark_id).await
}

/// Reduces a Content-Type to its lower-case media type ("text/html; charset=utf-8" is "text/html").
fn media_type(content_type: &str) -> String {
    let media = content_type.split(';').next().unwrap_or_default().trim().to_lowercase();
    if media.is_empty() {
        return "application/octet-stream".to_owned();
    }

    media
}
