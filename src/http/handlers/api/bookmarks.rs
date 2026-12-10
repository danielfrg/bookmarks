use laravel::db;
use laravel::http::{Created, NoContent};
use laravel::prelude::*;
use laravel::validation::Sometimes;
use serde::{Deserialize, Serialize};

use crate::actions::bookmarks::{self, Changes, Saved};
use crate::http::resources::BookmarkResource;
use crate::models::Bookmark;

const DEFAULT_LIMIT: u64 = 50;
const MAX_LIMIT: u64 = 500;

#[derive(Clone, Copy, Serialize, Deserialize, Enum)]
#[serde(rename_all = "snake_case")]
pub enum Unread {
    Yes,
    No,
}

#[derive(Clone, Copy, Serialize, Deserialize, Enum)]
#[serde(rename_all = "snake_case")]
pub enum Sort {
    AddedDesc,
    AddedAsc,
    ModifiedDesc,
    ModifiedAsc,
    TitleAsc,
    TitleDesc,
}

#[laravel::query]
pub struct ListQuery {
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

pub async fn index(Query(query): Query<ListQuery>) -> laravel::Result<Json<BookmarkList>> {
    let matching = Bookmark::query().when_some(query.unread, |bookmarks, unread| {
        bookmarks.filter(Bookmark::unread.eq(matches!(unread, Unread::Yes)))
    });
    let count = matching.clone().count().await?;

    let limit = match query.limit {
        0 => DEFAULT_LIMIT,
        limit => limit.min(MAX_LIMIT),
    };
    let sorted = match query.sort {
        Sort::AddedDesc => matching
            .order_by(Bookmark::created_at.desc())
            .order_by(Bookmark::id.desc()),
        Sort::AddedAsc => matching.order_by(Bookmark::created_at).order_by(Bookmark::id),
        Sort::ModifiedDesc => matching
            .order_by(Bookmark::updated_at.desc())
            .order_by(Bookmark::id.desc()),
        Sort::ModifiedAsc => matching.order_by(Bookmark::updated_at).order_by(Bookmark::id),
        Sort::TitleAsc => matching.order_by(db::raw!("lower(title)")).order_by(Bookmark::id),
        Sort::TitleDesc => matching
            .order_by(db::raw!("lower(title)").desc())
            .order_by(Bookmark::id.desc()),
    };
    let bookmarks = sorted
        .with(Bookmark::tags)
        .limit(limit)
        .offset(query.offset)
        .get()
        .await?;

    let results = bookmarks
        .into_iter()
        .map(|bookmark| SearchHit {
            bookmark: bookmark.into(),
            snippet: String::new(),
        })
        .collect();

    Ok(Json(BookmarkList { count, results }))
}

pub async fn store(_options: Query<SaveOptions>, Valid(input): Valid<NewBookmark>) -> laravel::Result<Response> {
    let changes = Changes {
        title: text(input.title),
        description: text(input.description),
        notes: text(input.notes),
        tags: sent(input.tags),
        unread: sent(input.unread),
    };

    Ok(match bookmarks::save(&input.url, changes).await? {
        Saved::Created(bookmark) => Created(BookmarkResource::from(bookmark)).into_response(),
        Saved::Merged(bookmark) => Json(BookmarkResource::from(bookmark)).into_response(),
    })
}

pub async fn show(mut bookmark: Bookmark) -> laravel::Result<Json<BookmarkResource>> {
    bookmark.load(Bookmark::tags).await?;

    Ok(Json(bookmark.into()))
}

pub async fn update(bookmark: Bookmark, Valid(input): Valid<EditBookmark>) -> laravel::Result<Json<BookmarkResource>> {
    let url = sent(input.url);
    let changes = Changes {
        title: text(input.title),
        description: text(input.description),
        notes: text(input.notes),
        tags: sent(input.tags),
        unread: sent(input.unread),
    };

    let bookmark = bookmarks::update(bookmark, url.as_deref(), changes).await?;

    Ok(Json(bookmark.into()))
}

pub async fn destroy(bookmark: Bookmark) -> laravel::Result<NoContent> {
    bookmark.delete().await?;

    Ok(NoContent)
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
