use laravel::cache;
use laravel::prelude::*;
use serde::Serialize;

use crate::http::resources::BookmarkResource;
use crate::models::{Bookmark, Settings, Tag};
use crate::services::fetch::Fetcher;
use crate::services::metadata::{self, Metadata};
use crate::support::auto_tags::auto_tags;
use crate::support::url;

#[laravel::query]
pub struct CheckQuery {
    #[validate(required, max_length(2048), url)]
    url: String,
}

#[derive(Serialize)]
pub struct BookmarkCheck {
    bookmark: Option<BookmarkResource>,
    basic_capture_only: bool,
    metadata: Metadata,
    auto_tags: Vec<String>,
}

pub async fn show(Query(query): Query<CheckQuery>) -> laravel::Result<Json<BookmarkCheck>> {
    let bookmark = Bookmark::detailed(Bookmark::query())
        .filter(Bookmark::url_normalized.eq(url::normalize(&query.url)))
        .first()
        .await?;

    Ok(Json(BookmarkCheck {
        basic_capture_only: bookmark.as_ref().is_some_and(Bookmark::has_only_basic_captures),
        bookmark: bookmark.map(Into::into),
        metadata: page_metadata(&query.url).await,
        auto_tags: tags_for(&query.url).await?,
    }))
}

/// The tags the auto-tagging rules would add to a new bookmark of `url`.
pub async fn tags_for(url: &str) -> laravel::Result<Vec<String>> {
    let settings = Settings::current().await?;

    Ok(Tag::normalize_names(auto_tags(&settings.auto_tag_rules, url)))
}

/// The page's metadata, remembered for a while: the add form asks again as the URL is typed. A
/// page that cannot be fetched has none.
pub async fn page_metadata(url: &str) -> Metadata {
    let key = format!("page-metadata:{url}");
    if let Ok(Some(cached)) = cache::get::<Metadata>(&key).await {
        return cached;
    }

    let Ok(fetcher) = laravel::resolve::<Fetcher>().await else {
        return Metadata::default();
    };
    let Ok(found) = metadata::fetch(&fetcher, url).await else {
        return Metadata::default();
    };
    let _ = cache::put(&key, &found, 10.minutes()).await;

    found
}
