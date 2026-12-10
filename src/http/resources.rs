use laravel::time::Timestamp;
use serde::Serialize;

use crate::models::{ApiToken, Archive, Bookmark, FilterUnread, ReaderStatus, SavedSearch, Settings, Source, Tag};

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
    pub reader_status: ReaderStatus,
}

/// Needs the bookmark's tags and archives loaded (`Bookmark::detailed`, `load_details`).
impl From<Bookmark> for BookmarkResource {
    fn from(bookmark: Bookmark) -> Self {
        let mut tags: Vec<String> = bookmark.tags.iter().map(|tag| tag.name.clone()).collect();
        tags.sort_unstable();

        Self {
            id: bookmark.id,
            archive_count: bookmark.archives.len() as u64,
            basic_capture_only: bookmark.has_only_basic_captures(),
            latest_archive_url: bookmark
                .latest_archive()
                .map(|archive| format!("/archives/{}", archive.id))
                .unwrap_or_default(),
            reader_status: bookmark.reader_status,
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
pub struct SettingsResource {
    pub default_unread: bool,
    pub items_per_page: i64,
    pub favicons_enabled: bool,
    pub previews_enabled: bool,
    pub wayback_enabled: bool,
    pub auto_tag_rules: String,
}

impl From<Settings> for SettingsResource {
    fn from(settings: Settings) -> Self {
        Self {
            default_unread: settings.default_unread,
            items_per_page: settings.items_per_page,
            favicons_enabled: settings.favicons_enabled,
            previews_enabled: settings.previews_enabled,
            wayback_enabled: settings.wayback_enabled,
            auto_tag_rules: settings.auto_tag_rules,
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

#[derive(Serialize)]
pub struct ArchiveResource {
    pub id: i64,
    pub source: Source,
    pub content_type: String,
    pub display_name: String,
    pub file_size: i64,
    pub created_at: Timestamp,
    pub view_url: String,
    pub download_url: String,
}

impl From<Archive> for ArchiveResource {
    fn from(archive: Archive) -> Self {
        Self {
            id: archive.id,
            source: archive.source,
            content_type: archive.content_type,
            display_name: archive.display_name,
            file_size: archive.file_size,
            created_at: archive.created_at,
            view_url: format!("/archives/{}", archive.id),
            download_url: format!("/archives/{}/download", archive.id),
        }
    }
}
