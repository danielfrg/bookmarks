use laravel::model::{BelongsTo, model};
use laravel::prelude::*;
use laravel::time::Timestamp;
use serde::{Deserialize, Serialize};

use crate::models::Bookmark;

#[derive(Clone, Copy, Debug, PartialEq, Eq, Serialize, Deserialize, Enum)]
#[serde(rename_all = "snake_case")]
pub enum Source {
    /// A full page snapshot from the browser extension.
    Extension,
    /// A basic capture fetched by the server, without JavaScript.
    Server,
    /// A file uploaded by hand.
    Upload,
    /// From a one-time migration; nothing creates new ones.
    Import,
}

impl Source {
    pub const fn as_str(self) -> &'static str {
        match self {
            Self::Extension => "extension",
            Self::Server => "server",
            Self::Upload => "upload",
            Self::Import => "import",
        }
    }
}

/// A saved full-page file of a bookmark. "Archive" always means the file, never a bookmark state.
#[model]
pub struct Archive {
    pub id: i64,
    pub bookmark_id: i64,
    pub source: Source,
    pub content_type: String,
    #[serde(skip)]
    pub file_name: String,
    pub display_name: String,
    pub file_size: i64,
    pub created_at: Timestamp,

    #[belongs_to]
    pub bookmark: BelongsTo<Bookmark>,
}

impl Archive {
    /// Reader text can be extracted from HTML and PDF archives.
    pub fn is_readable(&self) -> bool {
        matches!(self.content_type.as_str(), "text/html" | "application/pdf")
    }
}
