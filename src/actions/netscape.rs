use serde::Serialize;

use crate::actions::bookmarks::{self, Capture, Changes, Saved};
use crate::models::Bookmark;
use crate::services::netscape::{self, Entry};
use crate::support::url;

/// What an import did with the entries of its file.
#[derive(Debug, Default, Serialize)]
pub struct Imported {
    pub created: u64,
    pub updated: u64,
    /// Entries whose URL is not one a bookmark can have.
    pub skipped: u64,
}

/// Saves every entry of a Netscape file, without capturing the pages.
pub async fn import(html: &str) -> laravel::Result<Imported> {
    let mut imported = Imported::default();

    for entry in netscape::parse(html) {
        if !url::is_valid(&entry.url) {
            imported.skipped += 1;
            continue;
        }

        let existing = Bookmark::query()
            .with(Bookmark::tags)
            .filter(Bookmark::url_normalized.eq(url::normalize(&entry.url)))
            .first()
            .await?;
        let url = entry.url.clone();
        let changes = match existing {
            Some(existing) => merged_into(&existing, entry),
            None => new(entry),
        };

        match bookmarks::save_with(&url, changes, Capture::None).await? {
            Saved::Created(_) => imported.created += 1,
            Saved::Merged(_) => imported.updated += 1,
        }
    }

    Ok(imported)
}

/// Every bookmark as a Netscape file, oldest first.
pub async fn export() -> laravel::Result<String> {
    let bookmarks = Bookmark::query()
        .with(Bookmark::tags)
        .order_by(Bookmark::created_at)
        .order_by(Bookmark::id)
        .get()
        .await?;

    Ok(netscape::render(&bookmarks))
}

fn new(entry: Entry) -> Changes {
    Changes {
        title: not_empty(entry.title),
        description: Some(entry.description),
        notes: not_empty(entry.notes),
        tags: Some(entry.tags),
        unread: Some(entry.unread),
        created_at: entry.added,
        updated_at: entry.modified,
    }
}

/// Importing over a bookmark adds to it: tags are joined, and an empty or absent value in the
/// file never erases what is stored. Its dates stay as they are.
fn merged_into(existing: &Bookmark, entry: Entry) -> Changes {
    let mut tags: Vec<String> = existing.tags.iter().map(|tag| tag.name.clone()).collect();
    tags.extend(entry.tags);

    Changes {
        title: not_empty(entry.title),
        description: not_empty(entry.description),
        notes: not_empty(entry.notes),
        tags: Some(tags),
        unread: entry.unread.then_some(true),
        created_at: None,
        updated_at: None,
    }
}

fn not_empty(text: String) -> Option<String> {
    Some(text).filter(|text| !text.is_empty())
}
