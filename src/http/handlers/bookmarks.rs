use laravel::inertia::{self, props};
use laravel::prelude::*;
use laravel::time::Timestamp;
use laravel::validation::invalid;
use serde::{Deserialize, Serialize};

use crate::actions::bookmarks::{self, Saved, UrlTaken};
use crate::http::handlers::api::archives::newest_first;
use crate::http::handlers::api::bookmark_checks::{page_metadata, tags_for};
use crate::http::handlers::api::bookmarks::saved_expr;
use crate::http::handlers::api::saved_searches::in_order;
use crate::http::requests::{EditBookmark, NewBookmark};
use crate::http::resources::{ArchiveResource, BookmarkResource, TagResource};
use crate::models::{Bookmark, ReaderStatus, ReaderText, SavedSearch, Settings, Sort, Tag};
use crate::services::metadata::Metadata;
use crate::services::search::{self, Search};
use crate::support::query::Expr;
use crate::support::url;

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
    saved: Option<i64>,
    view: Option<i64>,
    edit: Option<i64>,
    read: Option<i64>,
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
    saved: Option<i64>,
}

/// What a list URL resolves to.
pub enum Listed {
    /// The search, or why its text could not be read.
    Search(Result<Search, String>),
    /// It names a saved search that no longer exists.
    SavedSearchGone,
}

/// A bookmark opened in a dialog; `bookmark` is null when it doesn't exist.
#[derive(Serialize)]
struct Opened {
    id: i64,
    bookmark: Option<BookmarkResource>,
    archives: Vec<ArchiveResource>,
    reader: Option<ReaderInfo>,
}

/// A bookmark's reader text without the text.
#[derive(Serialize)]
struct ReaderInfo {
    status: ReaderStatus,
    error: String,
    word_count: i64,
    extracted_at: Timestamp,
}

/// A bookmark opened in the reader; `bookmark` is null when it doesn't exist.
#[derive(Serialize)]
struct Reading {
    id: i64,
    bookmark: Option<BookmarkResource>,
    status: ReaderStatus,
    error: String,
    markdown: String,
    word_count: i64,
    extracted_at: Option<Timestamp>,
}

/// The bookmark being added, and the one already saved under its URL, if any.
#[derive(Serialize)]
struct Draft {
    url: String,
    title: String,
    existing: Option<BookmarkResource>,
    /// What the page says about itself, to prefill the form. Empty when it cannot be fetched.
    metadata: Metadata,
    /// What a new bookmark of this URL gets unless the form says otherwise.
    auto_tags: Vec<String>,
    default_unread: bool,
}

impl ListQuery {
    fn filters(&self) -> Filters<'_> {
        Filters {
            q: &self.q,
            filter: self.filter,
            sort: self.sort,
            page: self.page,
            saved: self.saved,
        }
    }

    /// The search this state asks for: its text, its saved search and its unread filter.
    pub async fn search(&self) -> laravel::Result<Listed> {
        let saved = match self.saved {
            Some(id) => match SavedSearch::find(id).await? {
                Some(saved) => saved_expr(&saved)?,
                None => return Ok(Listed::SavedSearchGone),
            },
            None => None,
        };

        Ok(Listed::Search(search::parse(&self.q).map(|expr| Search {
            expr: Expr::and_all([expr, saved]),
            unread: (self.filter == Filter::Unread).then_some(true),
            sort: self.sort,
            snippets: false,
        })))
    }

    pub fn has_saved_search(&self) -> bool {
        self.saved.is_some()
    }

    fn everything() -> Search {
        Search {
            expr: None,
            unread: None,
            sort: Sort::AddedDesc,
            snippets: false,
        }
    }

    fn is_adding(&self) -> bool {
        self.new.is_some() || self.url.is_some()
    }

    pub fn without_dialog(self) -> Self {
        Self {
            view: None,
            edit: None,
            read: None,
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
        if let Some(id) = self.saved {
            pairs.push(("saved", id.to_string()));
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
        if let Some(id) = self.read {
            pairs.push(("read", id.to_string()));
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

    pub fn redirect(&self) -> Redirect {
        Redirect::to("/").with_query(self.pairs())
    }
}

pub async fn index(Query(query): Query<ListQuery>) -> laravel::Result<Response> {
    let search = match query.search().await? {
        Listed::Search(search) => search,
        Listed::SavedSearchGone => {
            inertia::flash("notice", "That saved search no longer exists.")?;
            let without = ListQuery { saved: None, ..query };

            return Ok(without.redirect().into_response());
        }
    };
    let (search, search_error) = match search {
        Ok(search) => (search, None),
        Err(message) => (ListQuery::everything(), Some(message)),
    };
    // A search that could not be read finds nothing, rather than everything...
    let total = match search_error {
        Some(_) => 0,
        None => search.count().await?,
    };

    let settings = Settings::current().await?;
    let page_size = settings.items_per_page.unsigned_abs().max(1);

    let last_page = total.div_ceil(page_size).max(1);
    if query.page > last_page {
        let last = ListQuery {
            page: last_page,
            ..query
        };

        return Ok(last.redirect().into_response());
    }

    let viewing = opened(query.view).await?;
    let editing = opened(query.edit).await?;
    let draft = draft(&query, &settings).await?;
    let reading = reading(query.read).await?;

    let offset = (query.page - 1) * page_size;
    let bookmarks = inertia::try_lazy(move || page_of(search, total, page_size, offset));
    let tags = inertia::try_lazy(all_tags);
    let saved_searches = inertia::try_lazy(in_order);

    Ok(inertia::render(
        "Bookmarks/Index",
        props! {
            filters => query.filters(),
            bookmarks => bookmarks,
            total,
            page_size,
            search_error,
            tags => tags,
            saved_searches => saved_searches,
            viewing,
            editing,
            draft,
            reading,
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

    let bookmark = Bookmark::detailed(Bookmark::query()).find(id).await?;
    let archives = match &bookmark {
        Some(bookmark) => newest_first(bookmark).await?,
        None => Vec::new(),
    };

    let reader = ReaderText::first_where(ReaderText::bookmark_id.eq(id))
        .await?
        .map(|text| ReaderInfo {
            status: text.status,
            error: text.error,
            word_count: text.word_count,
            extracted_at: text.extracted_at,
        });

    Ok(Some(Opened {
        id,
        bookmark: bookmark.map(Into::into),
        archives,
        reader,
    }))
}

async fn reading(id: Option<i64>) -> laravel::Result<Option<Reading>> {
    let Some(id) = id else {
        return Ok(None);
    };

    let bookmark = Bookmark::detailed(Bookmark::query()).find(id).await?;
    let text = ReaderText::first_where(ReaderText::bookmark_id.eq(id)).await?;

    Ok(Some(Reading {
        id,
        bookmark: bookmark.map(Into::into),
        status: text.as_ref().map_or(ReaderStatus::None, |text| text.status),
        error: text.as_ref().map(|text| text.error.clone()).unwrap_or_default(),
        word_count: text.as_ref().map_or(0, |text| text.word_count),
        extracted_at: text.as_ref().map(|text| text.extracted_at),
        markdown: text.map(|text| text.markdown).unwrap_or_default(),
    }))
}

async fn draft(query: &ListQuery, settings: &Settings) -> laravel::Result<Option<Draft>> {
    if !query.is_adding() {
        return Ok(None);
    }

    let url = query.url.clone().unwrap_or_default();
    let existing = match url.as_str() {
        "" => None,
        url => {
            Bookmark::detailed(Bookmark::query())
                .filter(Bookmark::url_normalized.eq(url::normalize(url)))
                .first()
                .await?
        }
    };

    // Only a new page is looked up: an existing bookmark already has its own title.
    let metadata = match (&existing, url.as_str()) {
        (None, url) if url.starts_with("http://") || url.starts_with("https://") => page_metadata(url).await,
        _ => Metadata::default(),
    };

    Ok(Some(Draft {
        title: query.title.clone().unwrap_or_default(),
        existing: existing.map(Into::into),
        metadata,
        auto_tags: tags_for(&url).await?,
        default_unread: settings.default_unread,
        url,
    }))
}

async fn page_of(search: Search, total: u64, page_size: u64, offset: u64) -> laravel::Result<Vec<BookmarkResource>> {
    if total == 0 {
        return Ok(Vec::new());
    }

    let hits = search.hits(page_size, offset).await?;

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
