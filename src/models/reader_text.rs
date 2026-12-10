use laravel::model::model;
use laravel::prelude::*;
use laravel::time::Timestamp;
use serde::{Deserialize, Serialize};

#[derive(Clone, Copy, Debug, Default, PartialEq, Eq, Serialize, Deserialize, Enum)]
#[serde(rename_all = "snake_case")]
pub enum ReaderStatus {
    /// Extracted and stored.
    Ok,
    /// The latest archive could not be turned into text.
    Failed,
    /// Nothing to extract from yet.
    #[default]
    None,
}

/// Markdown extracted from a bookmark's latest readable archive. Separate from the archives: it is
/// stored, indexed for search, and can be extracted again.
#[model]
pub struct ReaderText {
    pub id: i64,
    pub bookmark_id: i64,
    pub archive_id: Option<i64>,
    pub status: ReaderStatus,
    pub title: String,
    pub markdown: String,
    pub error: String,
    pub word_count: i64,
    pub extracted_at: Timestamp,
}
