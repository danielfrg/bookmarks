use laravel::db;
use laravel::model::create;
use laravel::queue::{Queueable, job};
use laravel::task;

use crate::models::{Bookmark, ReaderStatus, ReaderText};
use crate::services::reader::{self, ReaderError};
use crate::services::{archive_files, search};

/// Extracts reader text from the bookmark's newest readable archive. Content that cannot be
/// extracted is recorded as failed, and is not tried again.
#[derive(Queueable)]
pub struct ExtractReaderText {
    pub bookmark_id: i64,
}

/// What an extraction produced, to store as the bookmark's reader text.
struct Outcome {
    archive_id: Option<i64>,
    status: ReaderStatus,
    title: String,
    markdown: String,
    error: String,
    word_count: i64,
}

impl Outcome {
    fn none() -> Self {
        Self {
            archive_id: None,
            status: ReaderStatus::None,
            title: String::new(),
            markdown: String::new(),
            error: String::new(),
            word_count: 0,
        }
    }

    fn failed(archive_id: i64, error: &str) -> Self {
        Self {
            archive_id: Some(archive_id),
            status: ReaderStatus::Failed,
            error: error.to_owned(),
            ..Self::none()
        }
    }
}

#[job(tries = 3, backoff = [30.seconds(), 1.minutes()], timeout = 5.minutes())]
impl ExtractReaderText {
    async fn handle(self) -> laravel::Result<()> {
        let Some(bookmark) = Bookmark::detailed(Bookmark::query()).find(self.bookmark_id).await? else {
            return Ok(());
        };
        let Some(archive) = bookmark.latest_readable_archive() else {
            return store(&bookmark, Outcome::none()).await;
        };
        let archive_id = archive.id;

        let outcome = match archive_files::read(&archive.file_name).await? {
            None => Outcome::failed(archive_id, "archive file could not be read"),
            Some(contents) => {
                let (content_type, url) = (archive.content_type.clone(), bookmark.url.clone());
                let extracted = task::spawn_blocking(move || reader::extract(&content_type, &contents, &url)).await?;

                match extracted {
                    Ok(text) => Outcome {
                        archive_id: Some(archive_id),
                        status: ReaderStatus::Ok,
                        title: text.title,
                        markdown: text.markdown,
                        error: String::new(),
                        word_count: text.word_count as i64,
                    },
                    Err(error @ (ReaderError::NoContent | ReaderError::Unsupported)) => {
                        Outcome::failed(archive_id, &error.to_string())
                    }
                    Err(ReaderError::Failed) => Outcome::failed(archive_id, "text could not be extracted"),
                }
            }
        };

        // Another extraction may have run for a newer archive meanwhile; never overwrite its text
        // with older content...
        let Some(current) = Bookmark::detailed(Bookmark::query()).find(self.bookmark_id).await? else {
            return Ok(());
        };
        if current.latest_readable_archive().map(|archive| archive.id) != Some(archive_id) {
            return Ok(());
        }

        store(&current, outcome).await
    }
}

/// Replaces the bookmark's reader text, its status, and its search index row together.
async fn store(bookmark: &Bookmark, outcome: Outcome) -> laravel::Result<()> {
    db::transaction(async |_| {
        ReaderText::query()
            .filter(ReaderText::bookmark_id.eq(bookmark.id))
            .delete()
            .await?;
        create!(ReaderText {
            bookmark_id: bookmark.id,
            archive_id: outcome.archive_id,
            status: outcome.status,
            title: outcome.title,
            markdown: outcome.markdown,
            error: outcome.error,
            word_count: outcome.word_count,
            extracted_at: laravel::now(),
        })
        .await?;

        // Not an edit of the bookmark: its modified time stays...
        let (id, status) = (bookmark.id, outcome.status);
        db::query!("UPDATE bookmarks SET reader_status = {status} WHERE id = {id}")
            .update()
            .await?;

        search::index(bookmark.id).await
    })
    .await
}
