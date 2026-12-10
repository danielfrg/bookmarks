use laravel::http::{Created, NoContent};
use laravel::prelude::*;
use laravel::validation::invalid;
use serde::{Deserialize, Serialize};

use crate::actions::bookmarks::{self, Saved};
use crate::http::requests::{EditBookmark, NewBookmark};
use crate::http::resources::BookmarkResource;
use crate::models::{Bookmark, SavedSearch, Sort};
use crate::services::search::{self, Search};
use crate::support::query::Expr;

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
    saved_search: Option<i64>,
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
    capture: Capture,
}

pub async fn index(Query(query): Query<ListQuery>) -> laravel::Result<Json<BookmarkList>> {
    let expr = match search::parse(&query.q) {
        Ok(expr) => expr,
        Err(message) => invalid!(q => message),
    };
    let saved = match query.saved_search {
        Some(id) => saved_expr(&SavedSearch::find_or_fail(id).await?)?,
        None => None,
    };
    let search = Search {
        expr: Expr::and_all([expr, saved]),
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

pub async fn store(Query(options): Query<SaveOptions>, Valid(input): Valid<NewBookmark>) -> laravel::Result<Response> {
    let (url, changes) = input.into_parts();
    let capture = match options.capture {
        Capture::Server => bookmarks::Capture::Server,
        Capture::None => bookmarks::Capture::None,
    };

    Ok(match bookmarks::save_with(&url, changes, capture).await? {
        Saved::Created(bookmark) => Created(BookmarkResource::from(bookmark)).into_response(),
        Saved::Merged(bookmark) => Json(BookmarkResource::from(bookmark)).into_response(),
    })
}

pub async fn show(mut bookmark: Bookmark) -> laravel::Result<Json<BookmarkResource>> {
    bookmark.load_details().await?;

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

/// The saved search's rules. It was valid when saved, so a rule that no longer parses is our bug.
pub fn saved_expr(saved: &SavedSearch) -> laravel::Result<Option<Expr>> {
    Ok(saved.expr()?)
}
