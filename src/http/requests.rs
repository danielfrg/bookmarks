use laravel::http::UploadedFile;
use laravel::prelude::*;
use laravel::validation::{Sometimes, invalid};

use serde::{Deserialize, Serialize};

use crate::actions::archives::NewArchive;
use crate::actions::bookmarks::Changes;
use crate::actions::bulk::{Action, Selection};
use crate::actions::saved_searches::Attributes;
use crate::actions::settings;
use crate::models::{FilterUnread, Sort, Source, Tag};
use crate::services::search::{self, Search};
use crate::support::query::Expr;

#[laravel::input]
#[validate(anyone)]
pub struct NewBookmark {
    #[validate(required, max_length(2048), url)]
    url: String,
    title: Sometimes<Option<String>>,
    description: Sometimes<Option<String>>,
    notes: Sometimes<Option<String>>,
    tags: Sometimes<Option<Vec<String>>>,
    unread: Sometimes<Option<bool>>,
}

impl NewBookmark {
    pub fn into_parts(self) -> (String, Changes) {
        let changes = Changes {
            title: text(self.title),
            description: text(self.description),
            notes: text(self.notes),
            tags: sent(self.tags),
            unread: sent(self.unread),
            ..Default::default()
        };

        (self.url, changes)
    }
}

#[laravel::input]
#[validate(anyone)]
pub struct EditBookmark {
    #[validate(max_length(2048), url)]
    url: Sometimes<Option<String>>,
    title: Sometimes<Option<String>>,
    description: Sometimes<Option<String>>,
    notes: Sometimes<Option<String>>,
    tags: Sometimes<Option<Vec<String>>>,
    unread: Sometimes<Option<bool>>,
}

impl EditBookmark {
    pub fn into_parts(self) -> (Option<String>, Changes) {
        let changes = Changes {
            title: text(self.title),
            description: text(self.description),
            notes: text(self.notes),
            tags: sent(self.tags),
            unread: sent(self.unread),
            ..Default::default()
        };

        (sent(self.url), changes)
    }
}

#[laravel::input]
#[validate(anyone)]
pub struct RenameTag {
    #[validate(required)]
    name: String,
}

#[laravel::input]
#[validate(anyone)]
pub struct NewToken {
    #[validate(required, max_length(100))]
    pub name: String,
}

impl RenameTag {
    /// The submitted name, normalized, or a validation error when it isn't exactly one tag name.
    pub fn single_name(&self) -> laravel::Result<String> {
        let mut names = Tag::normalize_names([&self.name]);
        if names.len() != 1 {
            invalid!(name => "The name field must be a single tag name.");
        }

        Ok(names.remove(0))
    }
}

#[laravel::input]
#[validate(anyone)]
pub struct SavedSearchInput {
    #[validate(required, max_length(255))]
    name: String,
    query: Option<String>,
    any_tags: Option<Vec<String>>,
    all_tags: Option<Vec<String>>,
    excluded_tags: Option<Vec<String>>,
    filter_unread: Option<FilterUnread>,
}

impl SavedSearchInput {
    /// The attributes to save, or a validation error when the search text does not parse.
    pub fn into_attributes(self) -> laravel::Result<Attributes> {
        let search = self.query.unwrap_or_default();
        if let Err(message) = search::parse(&search) {
            invalid!(query => message);
        }

        Ok(Attributes {
            name: self.name,
            search,
            any_tags: self.any_tags.unwrap_or_default(),
            all_tags: self.all_tags.unwrap_or_default(),
            excluded_tags: self.excluded_tags.unwrap_or_default(),
            filter_unread: self.filter_unread.unwrap_or_default(),
        })
    }
}

/// The settings to change; a setting that is not sent stays as it is.
#[laravel::input]
#[validate(anyone)]
pub struct EditSettings {
    default_unread: Option<bool>,
    #[validate(min_value(10), max_value(100))]
    items_per_page: Option<i64>,
    favicons_enabled: Option<bool>,
    previews_enabled: Option<bool>,
    wayback_enabled: Option<bool>,
    #[validate(max_length(20000))]
    auto_tag_rules: Sometimes<Option<String>>,
}

impl EditSettings {
    pub fn into_changes(self) -> settings::Changes {
        settings::Changes {
            default_unread: self.default_unread,
            items_per_page: self.items_per_page,
            favicons_enabled: self.favicons_enabled,
            previews_enabled: self.previews_enabled,
            wayback_enabled: self.wayback_enabled,
            auto_tag_rules: text(self.auto_tag_rules),
        }
    }
}

#[laravel::input]
#[validate(anyone)]
pub struct NetscapeFile {
    #[validate(required, max_kilobytes(16384))]
    file: UploadedFile,
}

impl NetscapeFile {
    pub async fn contents(&self) -> laravel::Result<String> {
        Ok(String::from_utf8_lossy(&self.file.bytes().await?).into_owned())
    }
}

#[laravel::input]
#[validate(anyone)]
pub struct SavedSearchOrder {
    #[validate(required)]
    pub ids: Vec<i64>,
}

#[derive(Clone, Copy, Debug, PartialEq, Eq, Serialize, Deserialize, Enum)]
#[serde(rename_all = "snake_case")]
pub enum BulkAction {
    Delete,
    Tag,
    Untag,
    Read,
    Unread,
    RefreshMetadata,
    Capture,
    Extract,
}

impl BulkAction {
    /// The action to run, or a validation error when it needs tags and none were sent.
    pub fn with_tags(self, tags: Option<Vec<String>>) -> laravel::Result<Action> {
        let tags = Tag::normalize_names(tags.unwrap_or_default());
        if matches!(self, Self::Tag | Self::Untag) && tags.is_empty() {
            invalid!(tags => "The tags field is required.");
        }

        Ok(match self {
            Self::Delete => Action::Delete,
            Self::Tag => Action::Tag(tags),
            Self::Untag => Action::Untag(tags),
            Self::Read => Action::MarkRead,
            Self::Unread => Action::MarkUnread,
            Self::RefreshMetadata => Action::RefreshMetadata,
            Self::Capture => Action::Capture,
            Self::Extract => Action::Extract,
        })
    }
}

/// A search that selects bookmarks for a bulk action. Deleting everything it matches is refused
/// when it matches every bookmark.
pub fn bulk_selection(search: Search, action: BulkAction, narrowed: bool) -> laravel::Result<Selection> {
    if action == BulkAction::Delete && !narrowed && search.unread.is_none() && matches_everything(search.expr.as_ref())
    {
        invalid!(query => "The search must not match every bookmark for a delete; select bookmarks instead.");
    }

    Ok(Selection::Matching(search))
}

/// No expression, terms without letters or digits (they produce no search tokens) and unknown
/// keywords all select every bookmark.
fn matches_everything(expr: Option<&Expr>) -> bool {
    match expr {
        None => true,
        Some(Expr::Term { text, .. }) => !text.chars().any(char::is_alphanumeric),
        Some(Expr::Keyword(name)) => !matches!(name.as_str(), "unread" | "untagged" | "basic" | "noarchive"),
        Some(Expr::And(left, right)) => matches_everything(Some(left)) && matches_everything(Some(right)),
        Some(Expr::Or(left, right)) => matches_everything(Some(left)) || matches_everything(Some(right)),
        Some(Expr::Tag(_) | Expr::Not(_)) => false,
    }
}

#[derive(Clone, Copy, Debug, PartialEq, Eq, Serialize, Deserialize, Enum)]
#[serde(rename_all = "snake_case")]
pub enum UnreadFilter {
    Yes,
    No,
}

#[laravel::input]
pub struct BulkQuery {
    q: Option<String>,
    unread: Option<UnreadFilter>,
}

/// The JSON API's bulk request: ids, or a query when there are no ids.
#[laravel::input]
#[validate(anyone)]
pub struct BulkRequest {
    ids: Option<Vec<i64>>,
    query: Option<BulkQuery>,
    #[validate(required)]
    action: BulkAction,
    tags: Option<Vec<String>>,
}

impl BulkRequest {
    pub fn into_parts(self) -> laravel::Result<(Selection, Action)> {
        let action = self.action.with_tags(self.tags)?;

        let ids = self.ids.unwrap_or_default();
        if !ids.is_empty() {
            return Ok((Selection::Ids(ids), action));
        }
        let Some(query) = self.query else {
            invalid!(ids => "The ids field is required when no query is given.");
        };

        let expr = match search::parse(query.q.as_deref().unwrap_or_default()) {
            Ok(expr) => expr,
            Err(message) => invalid!(query => message),
        };
        let search = Search {
            expr,
            unread: query.unread.map(|unread| unread == UnreadFilter::Yes),
            sort: Sort::AddedDesc,
            snippets: false,
        };

        Ok((bulk_selection(search, self.action, false)?, action))
    }
}

/// An archive file sent as a multipart form: the file, and where it came from.
#[laravel::input]
#[validate(anyone)]
pub struct ArchiveUpload {
    source: Option<Source>,
    #[validate(required)]
    file: UploadedFile,
}

impl ArchiveUpload {
    /// The archive to store. `import` only labels archives from a one-time migration.
    pub async fn into_archive(self) -> laravel::Result<NewArchive> {
        let source = self.source.unwrap_or(Source::Upload);
        if source == Source::Import {
            invalid!(source => "The source field must be extension, server or upload.");
        }

        let contents = self.file.bytes().await?;
        // A client that does not know the type (curl sends application/octet-stream) gets it
        // sniffed from the first bytes...
        let content_type = match self.file.client_content_type() {
            Some(claimed) if !claimed.is_empty() && !claimed.starts_with("application/octet-stream") => {
                claimed.to_owned()
            }
            _ => sniffed_type(self.file.content_type(), &contents),
        };
        let display_name = self.file.client_name().replace('\\', "/");
        let display_name = display_name.rsplit('/').next().unwrap_or_default().to_owned();

        Ok(NewArchive {
            source,
            content_type,
            display_name,
            contents,
        })
    }
}

fn sniffed_type(detected: Option<&str>, contents: &[u8]) -> String {
    if let Some(detected) = detected {
        return detected.to_owned();
    }

    let head = String::from_utf8_lossy(&contents[..contents.len().min(512)]).to_lowercase();
    if head.contains("<!doctype html") || head.contains("<html") {
        return "text/html".to_owned();
    }

    "application/octet-stream".to_owned()
}

/// The web UI's bulk request: the selected ids, or everything the list's current search matches.
#[laravel::input]
#[validate(anyone)]
pub struct BulkSelectionInput {
    pub ids: Option<Vec<i64>>,
    pub all_matching: Option<bool>,
    #[validate(required)]
    pub action: BulkAction,
    pub tags: Option<Vec<String>>,
}

// A text field sent empty arrives as null, and means "clear it"...
fn text(field: Sometimes<Option<String>>) -> Option<String> {
    match field {
        Sometimes::Present(value) => Some(value.unwrap_or_default()),
        Sometimes::Missing => None,
    }
}

fn sent<T>(field: Sometimes<Option<T>>) -> Option<T> {
    match field {
        Sometimes::Present(value) => value,
        Sometimes::Missing => None,
    }
}
