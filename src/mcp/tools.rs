//! What an agent can do: search, read, list tags and add. Each tool goes through the same
//! actions and services as the HTTP API.

use laravel::time::Timestamp;
use serde::Deserialize;
use serde::de::DeserializeOwned;
use serde_json::{Value, json};

use crate::actions::bookmarks::{self, Changes, Saved};
use crate::models::{Bookmark, ReaderStatus, ReaderText, Sort, Tag};
use crate::services::reader;
use crate::services::search::{self, Search};
use crate::support::url;

const DEFAULT_LIMIT: i64 = 10;
const MAX_LIMIT: i64 = 50;
const DEFAULT_MAX_CHARS: i64 = 8000;
const MAX_MAX_CHARS: i64 = 30000;

pub enum Failure {
    UnknownTool,
    /// The agent's mistake, in words it can act on.
    Refused(String),
    Internal(laravel::Error),
}

impl From<laravel::Error> for Failure {
    fn from(error: laravel::Error) -> Self {
        Self::Internal(error)
    }
}

fn refused<T>(message: impl Into<String>) -> Result<T, Failure> {
    Err(Failure::Refused(message.into()))
}

pub async fn call(name: &str, arguments: Value) -> Result<Value, Failure> {
    match name {
        "search_bookmarks" => search_bookmarks(input(arguments)?).await,
        "read_bookmark" => read_bookmark(input(arguments)?).await,
        "list_tags" => list_tags().await,
        "add_bookmark" => add_bookmark(input(arguments)?).await,
        _ => Err(Failure::UnknownTool),
    }
}

fn input<T: DeserializeOwned>(arguments: Value) -> Result<T, Failure> {
    serde_json::from_value(arguments).map_err(|error| Failure::Refused(format!("Invalid arguments: {error}")))
}

pub fn definitions() -> Value {
    let read_only =
        json!({ "readOnlyHint": true, "idempotentHint": true, "destructiveHint": false, "openWorldHint": false });
    let tags = json!({ "type": "array", "items": { "type": "string" } });

    json!([
        {
            "name": "search_bookmarks",
            "description": "Search saved bookmarks by topic across titles, tags, notes and the full saved page text. Returns matches with a snippet, ordered by relevance. Keyword-based: retry with other phrasings when results are thin.",
            "annotations": read_only,
            "inputSchema": {
                "type": "object",
                "properties": {
                    "query": { "type": "string", "description": "search text; supports #tag, !unread, !untagged, quoted phrases and and/or/not" },
                    "limit": { "type": "integer", "description": "results per page, default 10, max 50" },
                    "offset": { "type": "integer", "description": "results to skip; pass next_offset from the previous page" },
                },
                "required": ["query"],
            },
            "outputSchema": {
                "type": "object",
                "properties": {
                    "results": {
                        "type": "array",
                        "items": {
                            "type": "object",
                            "properties": {
                                "id": { "type": "integer" },
                                "title": { "type": "string" },
                                "url": { "type": "string" },
                                "tags": tags,
                                "date_added": { "type": "string" },
                                "snippet": { "type": "string" },
                                "reader_status": { "type": "string", "description": "ok, failed or none; read_bookmark has text only when ok" },
                            },
                            "required": ["id", "title", "url", "tags", "date_added", "snippet", "reader_status"],
                        },
                    },
                    "total": { "type": "integer" },
                    "next_offset": { "type": ["integer", "null"] },
                },
                "required": ["results", "total", "next_offset"],
            },
        },
        {
            "name": "read_bookmark",
            "description": "Read a bookmark's saved page text as markdown, in pages. Continue with offset=next_offset until next_offset is null. reader_text is null when no text was extracted (see reader_status).",
            "annotations": read_only,
            "inputSchema": {
                "type": "object",
                "properties": {
                    "id": { "type": "integer", "description": "bookmark id from search_bookmarks" },
                    "offset": { "type": "integer", "description": "character offset into the text; pass next_offset to continue" },
                    "max_chars": { "type": "integer", "description": "page size in characters, default 8000, max 30000" },
                },
                "required": ["id"],
            },
            "outputSchema": {
                "type": "object",
                "properties": {
                    "id": { "type": "integer" },
                    "url": { "type": "string" },
                    "title": { "type": "string" },
                    "description": { "type": "string" },
                    "tags": tags,
                    "notes": { "type": "string" },
                    "date_added": { "type": "string" },
                    "reader_text": {
                        "type": ["object", "null"],
                        "properties": {
                            "markdown": { "type": "string" },
                            "offset": { "type": "integer" },
                            "total_chars": { "type": "integer" },
                            "next_offset": { "type": ["integer", "null"] },
                            "word_count": { "type": "integer" },
                        },
                    },
                    "reader_status": { "type": "string" },
                    "reader_error": { "type": "string" },
                },
                "required": ["id", "url", "title", "description", "tags", "notes", "date_added", "reader_text", "reader_status"],
            },
        },
        {
            "name": "list_tags",
            "description": "List all tags with the number of bookmarks using each.",
            "annotations": read_only,
            "inputSchema": { "type": "object", "properties": {} },
            "outputSchema": {
                "type": "object",
                "properties": {
                    "tags": {
                        "type": "array",
                        "items": {
                            "type": "object",
                            "properties": { "name": { "type": "string" }, "count": { "type": "integer" } },
                            "required": ["name", "count"],
                        },
                    },
                },
                "required": ["tags"],
            },
        },
        {
            "name": "add_bookmark",
            "description": "Save a link. Only use when asked to save a link. Saving a URL that already exists keeps the existing bookmark: its tags, notes and title are preserved and any new tags are added.",
            "annotations": { "readOnlyHint": false, "idempotentHint": true, "destructiveHint": false, "openWorldHint": false },
            "inputSchema": {
                "type": "object",
                "properties": {
                    "url": { "type": "string", "description": "http(s) URL to save" },
                    "title": { "type": "string", "description": "optional; fetched from the page when omitted" },
                    "tags": tags,
                    "notes": { "type": "string" },
                    "unread": { "type": "boolean", "description": "mark as to-read" },
                },
                "required": ["url"],
            },
            "outputSchema": {
                "type": "object",
                "properties": {
                    "id": { "type": "integer" },
                    "created": { "type": "boolean", "description": "false when the URL was already saved and that bookmark was updated" },
                    "url": { "type": "string" },
                },
                "required": ["id", "created", "url"],
            },
        },
    ])
}

#[derive(Deserialize)]
struct SearchInput {
    #[serde(default)]
    query: String,
    limit: Option<i64>,
    offset: Option<i64>,
}

async fn search_bookmarks(input: SearchInput) -> Result<Value, Failure> {
    let limit = match input.limit.unwrap_or(0) {
        0 => DEFAULT_LIMIT,
        limit if (1..=MAX_LIMIT).contains(&limit) => limit,
        _ => return refused(format!("limit: must be between 1 and {MAX_LIMIT}")),
    };
    let Ok(offset) = u64::try_from(input.offset.unwrap_or(0)) else {
        return refused("offset: must not be negative");
    };
    let expr = match search::parse(&input.query) {
        Ok(expr) => expr,
        Err(message) => return refused(format!("query: {message}")),
    };

    let search = Search {
        expr,
        unread: None,
        sort: Sort::Relevance,
        snippets: true,
    };
    let total = search.count().await?;
    let hits = search.hits(limit.unsigned_abs(), offset).await?;

    let next = offset + hits.len() as u64;
    let results: Vec<Value> = hits
        .into_iter()
        .map(|hit| {
            json!({
                "id": hit.bookmark.id,
                "title": hit.bookmark.title,
                "url": hit.bookmark.url,
                "tags": tag_names(&hit.bookmark),
                "date_added": date(hit.bookmark.created_at),
                "snippet": hit.snippet,
                "reader_status": hit.bookmark.reader_status,
            })
        })
        .collect();

    Ok(json!({
        "next_offset": (!results.is_empty() && next < total).then_some(next),
        "results": results,
        "total": total,
    }))
}

#[derive(Deserialize)]
struct ReadInput {
    id: i64,
    offset: Option<i64>,
    max_chars: Option<i64>,
}

async fn read_bookmark(input: ReadInput) -> Result<Value, Failure> {
    let max_chars = match input.max_chars.unwrap_or(0) {
        0 => DEFAULT_MAX_CHARS,
        max_chars if (1..=MAX_MAX_CHARS).contains(&max_chars) => max_chars,
        _ => return refused(format!("max_chars: must be between 1 and {MAX_MAX_CHARS}")),
    };
    let Ok(offset) = usize::try_from(input.offset.unwrap_or(0)) else {
        return refused("offset: must not be negative");
    };
    let Some(bookmark) = Bookmark::query().with(Bookmark::tags).find(input.id).await? else {
        return refused("Bookmark not found");
    };

    let text = ReaderText::first_where(ReaderText::bookmark_id.eq(bookmark.id)).await?;
    let status = text.as_ref().map_or(ReaderStatus::None, |text| text.status);

    let mut output = json!({
        "id": bookmark.id,
        "url": bookmark.url,
        "title": bookmark.title,
        "description": bookmark.description,
        "tags": tag_names(&bookmark),
        "notes": bookmark.notes,
        "date_added": date(bookmark.created_at),
        "reader_text": null,
        "reader_status": status,
    });

    match (status, text) {
        (ReaderStatus::Ok, Some(text)) => {
            let Some(page) = reader::page(&text.markdown, offset, max_chars.unsigned_abs() as usize) else {
                return refused("offset: is past the end of the text");
            };
            output["reader_text"] = json!({
                "markdown": page.markdown,
                "offset": offset,
                "total_chars": page.total_chars,
                "next_offset": page.next_offset,
                "word_count": text.word_count,
            });
        }
        (ReaderStatus::Failed, Some(text)) => output["reader_error"] = json!(text.error),
        _ => {}
    }

    Ok(output)
}

async fn list_tags() -> Result<Value, Failure> {
    let tags = Tag::query()
        .with_count(Tag::bookmarks)
        .order_by(Tag::name)
        .get()
        .await?;
    let tags: Vec<Value> = tags
        .into_iter()
        .map(|tag| json!({ "name": tag.name, "count": tag.bookmarks.count() }))
        .collect();

    Ok(json!({ "tags": tags }))
}

#[derive(Deserialize)]
struct AddInput {
    url: String,
    title: Option<String>,
    tags: Option<Vec<String>>,
    notes: Option<String>,
    unread: Option<bool>,
}

async fn add_bookmark(input: AddInput) -> Result<Value, Failure> {
    if !url::is_valid(&input.url) {
        return refused("url: must be an http or https URL");
    }

    let existing = Bookmark::query()
        .with(Bookmark::tags)
        .filter(Bookmark::url_normalized.eq(url::normalize(&input.url)))
        .first()
        .await?;
    let changes = match existing {
        // What is already there was curated by its owner: only new tags are added.
        Some(existing) => {
            let mut tags = tag_names(&existing);
            tags.extend(input.tags.unwrap_or_default());

            Changes {
                tags: Some(tags),
                ..Default::default()
            }
        }
        None => Changes {
            title: input.title,
            notes: input.notes,
            tags: input.tags,
            unread: input.unread,
            ..Default::default()
        },
    };

    let (bookmark, created) = match bookmarks::save(input.url.trim(), changes).await? {
        Saved::Created(bookmark) => (bookmark, true),
        Saved::Merged(bookmark) => (bookmark, false),
    };

    Ok(json!({ "id": bookmark.id, "created": created, "url": bookmark.url }))
}

fn tag_names(bookmark: &Bookmark) -> Vec<String> {
    bookmark.tags.iter().map(|tag| tag.name.clone()).collect()
}

fn date(at: Timestamp) -> String {
    at.strftime("%Y-%m-%dT%H:%M:%SZ").to_string()
}
