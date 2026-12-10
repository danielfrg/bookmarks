use laravel::db;
use laravel::errors::Status;
use laravel::model::create;
use laravel::time::Timestamp;

use crate::config::bookmarks::Bookmarks;
use crate::jobs::{CapturePage, FetchMetadata, SaveToWayback, remove_preview_if_unused};
use crate::models::{Bookmark, Settings, Tag};
use crate::services::{archive_files, search};
use crate::support::auto_tags::auto_tags;
use crate::support::url;

/// The fields a caller may set; `None` leaves the field as it is.
#[derive(Clone, Default)]
pub struct Changes {
    pub title: Option<String>,
    pub description: Option<String>,
    pub notes: Option<String>,
    pub tags: Option<Vec<String>>,
    pub unread: Option<bool>,
    /// When it was added and last modified, for a bookmark that comes from somewhere else. Only a
    /// new bookmark takes them.
    pub created_at: Option<Timestamp>,
    pub updated_at: Option<Timestamp>,
}

pub enum Saved {
    Created(Bookmark),
    Merged(Bookmark),
}

#[derive(Debug, thiserror::Error, Status)]
#[error("A bookmark with this URL already exists.")]
#[status(409)]
pub struct UrlTaken;

/// Whether the server saves a basic capture of the page when a bookmark is saved.
#[derive(Clone, Copy, Debug, PartialEq, Eq)]
pub enum Capture {
    /// Capture a new bookmark, and an existing one that has no archive yet.
    Server,
    None,
}

/// Creates the bookmark for `url`, or applies `changes` to the one whose normalized URL matches,
/// and queues the usual background work.
pub async fn save(url: &str, changes: Changes) -> laravel::Result<Saved> {
    save_with(url, changes, Capture::Server).await
}

/// Like `save`, with a choice about capturing the page.
pub async fn save_with(url: &str, changes: Changes, capture: Capture) -> laravel::Result<Saved> {
    let saved = store(url, changes).await?;

    match &saved {
        Saved::Created(bookmark) => {
            FetchMetadata {
                bookmark_id: bookmark.id,
            }
            .dispatch()
            .await?;
            if capture == Capture::Server {
                CapturePage {
                    bookmark_id: bookmark.id,
                }
                .dispatch()
                .await?;
            }
            if Settings::current().await?.wayback_enabled {
                SaveToWayback {
                    bookmark_id: bookmark.id,
                }
                .dispatch()
                .await?;
            }
        }
        Saved::Merged(bookmark) => {
            if capture == Capture::Server && bookmark.archives.is_empty() {
                CapturePage {
                    bookmark_id: bookmark.id,
                }
                .dispatch()
                .await?;
            }
        }
    }

    Ok(saved)
}

async fn store(url: &str, changes: Changes) -> laravel::Result<Saved> {
    let normalized = url::normalize(url);

    if let Some(existing) = find_by_normalized_url(&normalized).await? {
        return Ok(Saved::Merged(update(existing, None, changes).await?));
    }

    let new = for_new_bookmark(url, changes.clone(), &Settings::current().await?);

    match db::transaction(async |_| create(url, &normalized, &new).await).await {
        Ok(bookmark) => Ok(Saved::Created(bookmark)),
        // A concurrent save of the same URL won the race, so merge into it...
        Err(error) if db::is_unique_violation(&error) => {
            let Some(existing) = find_by_normalized_url(&normalized).await? else {
                return Err(error);
            };

            Ok(Saved::Merged(update(existing, None, changes).await?))
        }
        Err(error) => Err(error),
    }
}

/// A new bookmark is unread when the settings say so and the save does not, and gets the tags of
/// the auto-tagging rules its URL matches.
fn for_new_bookmark(url: &str, mut changes: Changes, settings: &Settings) -> Changes {
    changes.unread = changes.unread.or(Some(settings.default_unread));

    let mut tags = changes.tags.unwrap_or_default();
    tags.extend(auto_tags(&settings.auto_tag_rules, url));
    changes.tags = Some(tags);

    changes
}

/// Applies `changes`, and `url` when given, to `bookmark`.
pub async fn update(bookmark: Bookmark, url: Option<&str>, changes: Changes) -> laravel::Result<Bookmark> {
    db::transaction(async |_| apply(bookmark, url, &changes).await).await
}

/// Deletes `bookmark` with its tag links, its archives (rows and files) and its search index row.
pub async fn delete(mut bookmark: Bookmark) -> laravel::Result<()> {
    bookmark.load(Bookmark::archives).await?;
    let (id, preview) = (bookmark.id, bookmark.preview_file.clone());
    let files: Vec<String> = bookmark
        .archives
        .iter()
        .map(|archive| archive.file_name.clone())
        .collect();

    db::transaction(async |_| {
        bookmark.delete().await?;

        search::remove(id).await
    })
    .await?;

    // Only once the rows are gone for good...
    for file in files {
        archive_files::remove(&file).await?;
    }
    archive_files::remove_directory(id).await?;

    if let Some(preview) = preview {
        remove_preview_if_unused(&preview, laravel::config().section::<Bookmarks>()).await?;
    }

    Ok(())
}

async fn find_by_normalized_url(normalized: &str) -> laravel::Result<Option<Bookmark>> {
    Bookmark::first_where(Bookmark::url_normalized.eq(normalized)).await
}

async fn create(url: &str, normalized: &str, changes: &Changes) -> laravel::Result<Bookmark> {
    let mut create = Bookmark::create().url(url).url_normalized(normalized);

    if let Some(title) = &changes.title {
        create = create.title(title);
    }
    if let Some(description) = &changes.description {
        create = create.description(description);
    }
    if let Some(notes) = &changes.notes {
        create = create.notes(notes);
    }
    if let Some(unread) = changes.unread {
        create = create.unread(unread);
    }

    if let Some(added) = changes.created_at {
        create = create.created_at(added).updated_at(changes.updated_at.unwrap_or(added));
    }

    let bookmark = create.await?;

    with_tags(bookmark, changes.tags.as_deref()).await
}

async fn apply(mut bookmark: Bookmark, url: Option<&str>, changes: &Changes) -> laravel::Result<Bookmark> {
    let normalized = url.map(url::normalize);
    if let Some(normalized) = &normalized
        && is_taken_by_another(normalized, bookmark.id).await?
    {
        return Err(UrlTaken.into());
    }

    let mut update = bookmark.update().updated_at(laravel::now());

    if let (Some(url), Some(normalized)) = (url, normalized) {
        update = update.url(url).url_normalized(normalized);
    }
    if let Some(title) = &changes.title {
        update = update.title(title);
    }
    if let Some(description) = &changes.description {
        update = update.description(description);
    }
    if let Some(notes) = &changes.notes {
        update = update.notes(notes);
    }
    if let Some(unread) = changes.unread {
        update = update.unread(unread);
    }

    update.await?;

    with_tags(bookmark, changes.tags.as_deref()).await
}

async fn is_taken_by_another(normalized: &str, id: i64) -> laravel::Result<bool> {
    Bookmark::query()
        .filter(Bookmark::url_normalized.eq(normalized) & Bookmark::id.ne(id))
        .exists()
        .await
}

/// Syncs the tags when given, then brings the search index up to date.
async fn with_tags(mut bookmark: Bookmark, names: Option<&[String]>) -> laravel::Result<Bookmark> {
    if let Some(names) = names {
        let mut ids = Vec::new();
        for name in Tag::normalize_names(names) {
            let tag = Tag::first_or_create(Tag::name.eq(&name), create!(Tag { .. })).await?;
            ids.push(tag.id);
        }

        bookmark.tags().sync(ids).await?;
    }

    search::index(bookmark.id).await?;

    bookmark.load_details().await?;

    Ok(bookmark)
}
