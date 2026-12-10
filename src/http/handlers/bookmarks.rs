use laravel::inertia::{self, props};
use laravel::prelude::*;
use laravel::validation::invalid;
use serde::{Deserialize, Serialize};

use crate::actions::bookmarks::{self, Saved, UrlTaken};
use crate::http::requests::{EditBookmark, NewBookmark};
use crate::http::resources::{BookmarkResource, TagResource};
use crate::models::{Bookmark, Sort, Tag};
use crate::services::search::{self, Search};
use crate::support::url;

pub const PAGE_SIZE: u64 = 30;

#[derive(Clone, Copy, PartialEq, Eq, Serialize, Deserialize, Enum)]
#[serde(rename_all = "snake_case")]
pub enum Filter {
    All,
    Unread,
}

/// The list's state, all of it in the query string: what to show, and which dialog is open over it.
#[laravel::query]
#[derive(Clone)]
pub struct ListQuery {
    #[default]
    q: String,
    #[default = Filter::All]
    filter: Filter,
    #[default = Sort::AddedDesc]
    sort: Sort,
    #[default = 1]
    #[validate(min_value(1))]
    page: u64,
    view: Option<i64>,
    edit: Option<i64>,
    new: Option<String>,
    url: Option<String>,
    title: Option<String>,
}

#[derive(Serialize)]
struct Filters<'a> {
    q: &'a str,
    filter: Filter,
    sort: Sort,
    page: u64,
}

/// A bookmark opened in a dialog; `bookmark` is null when it doesn't exist.
#[derive(Serialize)]
struct Opened {
    id: i64,
    bookmark: Option<BookmarkResource>,
}

/// The bookmark being added, and the one already saved under its URL, if any.
#[derive(Serialize)]
struct Draft {
    url: String,
    title: String,
    existing: Option<BookmarkResource>,
}

impl ListQuery {
    fn filters(&self) -> Filters<'_> {
        Filters {
            q: &self.q,
            filter: self.filter,
            sort: self.sort,
            page: self.page,
        }
    }

    fn is_adding(&self) -> bool {
        self.new.is_some() || self.url.is_some()
    }

    fn without_dialog(self) -> Self {
        Self {
            view: None,
            edit: None,
            new: None,
            url: None,
            title: None,
            ..self
        }
    }

    /// The query string for this state, defaults omitted.
    fn pairs(&self) -> Vec<(&'static str, String)> {
        let mut pairs = Vec::new();
        if !self.q.is_empty() {
            pairs.push(("q", self.q.clone()));
        }
        if self.filter != Filter::All {
            pairs.push(("filter", "unread".to_owned()));
        }
        if self.sort != Sort::AddedDesc {
            pairs.push(("sort", self.sort.as_str().to_owned()));
        }
        if self.page > 1 {
            pairs.push(("page", self.page.to_string()));
        }
        if let Some(id) = self.view {
            pairs.push(("view", id.to_string()));
        }
        if let Some(id) = self.edit {
            pairs.push(("edit", id.to_string()));
        }
        if self.is_adding() {
            pairs.push(("new", "1".to_owned()));
        }
        if let Some(url) = &self.url {
            pairs.push(("url", url.clone()));
        }
        if let Some(title) = &self.title {
            pairs.push(("title", title.clone()));
        }

        pairs
    }

    fn redirect(&self) -> Redirect {
        Redirect::to("/").with_query(self.pairs())
    }
}

pub async fn index(Query(query): Query<ListQuery>) -> laravel::Result<Response> {
    let (expr, search_error) = match search::parse(&query.q) {
        Ok(expr) => (expr, None),
        Err(message) => (None, Some(message)),
    };
    let search = Search {
        expr,
        unread: (query.filter == Filter::Unread).then_some(true),
        sort: query.sort,
        snippets: false,
    };
    // A search that could not be read finds nothing, rather than everything...
    let total = match search_error {
        Some(_) => 0,
        None => search.count().await?,
    };

    let last_page = total.div_ceil(PAGE_SIZE).max(1);
    if query.page > last_page {
        let last = ListQuery {
            page: last_page,
            ..query
        };

        return Ok(last.redirect().into_response());
    }

    let viewing = opened(query.view).await?;
    let editing = opened(query.edit).await?;
    let draft = draft(&query).await?;

    let offset = (query.page - 1) * PAGE_SIZE;
    let bookmarks = inertia::try_lazy(move || page_of(search, total, offset));
    let tags = inertia::try_lazy(all_tags);

    Ok(inertia::render(
        "Bookmarks/Index",
        props! {
            filters => query.filters(),
            bookmarks => bookmarks,
            total,
            page_size => PAGE_SIZE,
            search_error,
            tags => tags,
            viewing,
            editing,
            draft,
        },
    )
    .into_response())
}

pub async fn store(Query(query): Query<ListQuery>, Valid(input): Valid<NewBookmark>) -> laravel::Result<Redirect> {
    let (url, changes) = input.into_parts();

    let (Saved::Created(bookmark) | Saved::Merged(bookmark)) = bookmarks::save(&url, changes).await?;

    let details = ListQuery {
        view: Some(bookmark.id),
        ..query.without_dialog()
    };

    Ok(details.redirect())
}

pub async fn update(
    bookmark: Bookmark,
    Query(query): Query<ListQuery>,
    Valid(input): Valid<EditBookmark>,
) -> laravel::Result<Redirect> {
    let (url, changes) = input.into_parts();

    match bookmarks::update(bookmark, url.as_deref(), changes).await {
        Ok(_) => Ok(query.redirect()),
        Err(error) if error.is::<UrlTaken>() => invalid!(url => "A bookmark with this URL already exists."),
        Err(error) => Err(error),
    }
}

pub async fn destroy(bookmark: Bookmark, Query(query): Query<ListQuery>) -> laravel::Result<Redirect> {
    bookmarks::delete(bookmark).await?;

    Ok(query.redirect())
}

async fn opened(id: Option<i64>) -> laravel::Result<Option<Opened>> {
    let Some(id) = id else {
        return Ok(None);
    };

    let bookmark = Bookmark::query().with(Bookmark::tags).find(id).await?;

    Ok(Some(Opened {
        id,
        bookmark: bookmark.map(Into::into),
    }))
}

async fn draft(query: &ListQuery) -> laravel::Result<Option<Draft>> {
    if !query.is_adding() {
        return Ok(None);
    }

    let url = query.url.clone().unwrap_or_default();
    let existing = match url.as_str() {
        "" => None,
        url => {
            Bookmark::query()
                .with(Bookmark::tags)
                .filter(Bookmark::url_normalized.eq(url::normalize(url)))
                .first()
                .await?
        }
    };

    Ok(Some(Draft {
        url,
        title: query.title.clone().unwrap_or_default(),
        existing: existing.map(Into::into),
    }))
}

async fn page_of(search: Search, total: u64, offset: u64) -> laravel::Result<Vec<BookmarkResource>> {
    if total == 0 {
        return Ok(Vec::new());
    }

    let hits = search.hits(PAGE_SIZE, offset).await?;

    Ok(hits.into_iter().map(|hit| hit.bookmark.into()).collect())
}

async fn all_tags() -> laravel::Result<Vec<TagResource>> {
    let tags = Tag::query()
        .with_count(Tag::bookmarks)
        .order_by(Tag::name)
        .get()
        .await?;

    Ok(tags.into_iter().map(Into::into).collect())
}
