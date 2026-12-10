use laravel::http::{Created, NoContent};
use laravel::prelude::*;
use laravel::validation::invalid;
use serde::{Deserialize, Serialize};

use crate::actions::bookmarks::{self, Saved};
use crate::http::requests::{EditBookmark, NewBookmark};
use crate::http::resources::BookmarkResource;
use crate::models::{Bookmark, Sort};
use crate::services::search::{self, Search};

const DEFAULT_LIMIT: u64 = 50;
const MAX_LIMIT: u64 = 500;

#[derive(Clone, Copy, Serialize, Deserialize, Enum)]
#[serde(rename_all = "snake_case")]
pub enum Unread {
    Yes,
    No,
}

#[laravel::query]
pub struct ListQuery {
    #[default]
    q: String,
    unread: Option<Unread>,
    #[default = Sort::AddedDesc]
    sort: Sort,
    #[default = DEFAULT_LIMIT]
    limit: u64,
    #[default = 0]
    offset: u64,
}

#[derive(Serialize)]
pub struct BookmarkList {
    count: u64,
    results: Vec<SearchHit>,
}

#[derive(Serialize)]
struct SearchHit {
    #[serde(flatten)]
    bookmark: BookmarkResource,
    snippet: String,
}

#[derive(Clone, Copy, Serialize, Deserialize, Enum)]
#[serde(rename_all = "snake_case")]
pub enum Capture {
    Server,
    None,
}

#[laravel::query]
pub struct SaveOptions {
    #[default = Capture::Server]
    #[allow(dead_code)]
    capture: Capture,
}

pub async fn index(Query(query): Query<ListQuery>) -> laravel::Result<Json<BookmarkList>> {
    let expr = match search::parse(&query.q) {
        Ok(expr) => expr,
        Err(message) => invalid!(q => message),
    };
    let search = Search {
        expr,
        unread: query.unread.map(|unread| matches!(unread, Unread::Yes)),
        sort: query.sort,
        snippets: !query.q.is_empty(),
    };
    let limit = match query.limit {
        0 => DEFAULT_LIMIT,
        limit => limit.min(MAX_LIMIT),
    };

    let count = search.count().await?;
    let results = search
        .hits(limit, query.offset)
        .await?
        .into_iter()
        .map(|hit| SearchHit {
            bookmark: hit.bookmark.into(),
            snippet: hit.snippet,
        })
        .collect();

    Ok(Json(BookmarkList { count, results }))
}

pub async fn store(_options: Query<SaveOptions>, Valid(input): Valid<NewBookmark>) -> laravel::Result<Response> {
    let (url, changes) = input.into_parts();

    Ok(match bookmarks::save(&url, changes).await? {
        Saved::Created(bookmark) => Created(BookmarkResource::from(bookmark)).into_response(),
        Saved::Merged(bookmark) => Json(BookmarkResource::from(bookmark)).into_response(),
    })
}

pub async fn show(mut bookmark: Bookmark) -> laravel::Result<Json<BookmarkResource>> {
    bookmark.load(Bookmark::tags).await?;

    Ok(Json(bookmark.into()))
}

pub async fn update(bookmark: Bookmark, Valid(input): Valid<EditBookmark>) -> laravel::Result<Json<BookmarkResource>> {
    let (url, changes) = input.into_parts();

    let bookmark = bookmarks::update(bookmark, url.as_deref(), changes).await?;

    Ok(Json(bookmark.into()))
}

pub async fn destroy(bookmark: Bookmark) -> laravel::Result<NoContent> {
    bookmarks::delete(bookmark).await?;

    Ok(NoContent)
}
