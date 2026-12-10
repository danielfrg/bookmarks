use laravel::time::Timestamp;
use serde::Serialize;

use crate::models::{ApiToken, Bookmark, FilterUnread, SavedSearch, Tag};

/// The bookmark shape shared by the API's clients.
#[derive(Serialize)]
pub struct BookmarkResource {
    pub id: i64,
    pub url: String,
    pub title: String,
    pub description: String,
    pub notes: String,
    pub tags: Vec<String>,
    pub unread: bool,
    pub favicon_url: String,
    pub preview_image_url: String,
    pub web_archive_url: String,
    pub date_added: Timestamp,
    pub date_modified: Timestamp,
    pub archive_count: u64,
    pub basic_capture_only: bool,
    pub latest_archive_url: String,
    pub reader_status: &'static str,
}

impl From<Bookmark> for BookmarkResource {
    fn from(bookmark: Bookmark) -> Self {
        let mut tags: Vec<String> = bookmark.tags.iter().map(|tag| tag.name.clone()).collect();
        tags.sort_unstable();

        Self {
            id: bookmark.id,
            url: bookmark.url,
            title: bookmark.title,
            description: bookmark.description,
            notes: bookmark.notes,
            tags,
            unread: bookmark.unread,
            favicon_url: file_url("/favicons", bookmark.favicon_file),
            preview_image_url: file_url("/previews", bookmark.preview_file),
            web_archive_url: bookmark.web_archive_url.unwrap_or_default(),
            date_added: bookmark.created_at,
            date_modified: bookmark.updated_at,
            archive_count: 0,
            basic_capture_only: false,
            latest_archive_url: String::new(),
            reader_status: "none",
        }
    }
}

fn file_url(prefix: &str, file: Option<String>) -> String {
    file.map(|name| format!("{prefix}/{name}")).unwrap_or_default()
}

#[derive(Serialize)]
pub struct TagResource {
    pub id: i64,
    pub name: String,
    pub count: u64,
}

/// Requires the tag's bookmarks to be counted (`with_count(Tag::bookmarks)`).
impl From<Tag> for TagResource {
    fn from(tag: Tag) -> Self {
        Self {
            id: tag.id,
            count: tag.bookmarks.count(),
            name: tag.name,
        }
    }
}

/// An API token without its secret or its hash.
#[derive(Serialize)]
pub struct TokenResource {
    pub id: i64,
    pub name: String,
    pub prefix: String,
    pub created_at: Timestamp,
    pub last_used_at: Option<Timestamp>,
}

impl From<ApiToken> for TokenResource {
    fn from(token: ApiToken) -> Self {
        Self {
            id: token.id,
            name: token.name,
            prefix: token.prefix,
            created_at: token.created_at,
            last_used_at: token.last_used_at,
        }
    }
}

#[derive(Serialize)]
pub struct SavedSearchResource {
    pub id: i64,
    pub name: String,
    pub query: String,
    pub any_tags: Vec<String>,
    pub all_tags: Vec<String>,
    pub excluded_tags: Vec<String>,
    pub filter_unread: FilterUnread,
    pub order: i64,
    pub date_created: Timestamp,
    pub date_modified: Timestamp,
}

impl From<SavedSearch> for SavedSearchResource {
    fn from(saved: SavedSearch) -> Self {
        Self {
            id: saved.id,
            name: saved.name,
            query: saved.search,
            any_tags: saved.any_tags.0,
            all_tags: saved.all_tags.0,
            excluded_tags: saved.excluded_tags.0,
            filter_unread: saved.filter_unread,
            order: saved.sort_order,
            date_created: saved.created_at,
            date_modified: saved.updated_at,
        }
    }
}
