use laravel::db;
use laravel::errors::Status;
use laravel::model::create;

use crate::models::{Bookmark, Tag};
use crate::services::{archive_files, search};
use crate::support::url;

/// The fields a caller may set; `None` leaves the field as it is.
#[derive(Clone, Default)]
pub struct Changes {
    pub title: Option<String>,
    pub description: Option<String>,
    pub notes: Option<String>,
    pub tags: Option<Vec<String>>,
    pub unread: Option<bool>,
}

pub enum Saved {
    Created(Bookmark),
    Merged(Bookmark),
}

#[derive(Debug, thiserror::Error, Status)]
#[error("A bookmark with this URL already exists.")]
#[status(409)]
pub struct UrlTaken;

/// Creates the bookmark for `url`, or applies `changes` to the one whose normalized URL matches.
pub async fn save(url: &str, changes: Changes) -> laravel::Result<Saved> {
    let normalized = url::normalize(url);

    if let Some(existing) = find_by_normalized_url(&normalized).await? {
        return Ok(Saved::Merged(update(existing, None, changes).await?));
    }

    match db::transaction(async |_| create(url, &normalized, &changes).await).await {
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

/// Applies `changes`, and `url` when given, to `bookmark`.
pub async fn update(bookmark: Bookmark, url: Option<&str>, changes: Changes) -> laravel::Result<Bookmark> {
    db::transaction(async |_| apply(bookmark, url, &changes).await).await
}

/// Deletes `bookmark` with its tag links, its archives (rows and files) and its search index row.
pub async fn delete(mut bookmark: Bookmark) -> laravel::Result<()> {
    bookmark.load(Bookmark::archives).await?;
    let id = bookmark.id;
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
    archive_files::remove_directory(id).await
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
