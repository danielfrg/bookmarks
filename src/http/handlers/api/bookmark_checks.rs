use laravel::prelude::*;
use serde::Serialize;

use crate::http::resources::BookmarkResource;
use crate::models::Bookmark;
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

#[derive(Default, Serialize)]
struct Metadata {
    title: String,
    description: String,
    preview_image_url: String,
}

pub async fn show(Query(query): Query<CheckQuery>) -> laravel::Result<Json<BookmarkCheck>> {
    let bookmark = Bookmark::query()
        .with(Bookmark::tags)
        .filter(Bookmark::url_normalized.eq(url::normalize(&query.url)))
        .first()
        .await?;

    Ok(Json(BookmarkCheck {
        bookmark: bookmark.map(Into::into),
        basic_capture_only: false,
        metadata: Metadata::default(),
        auto_tags: Vec::new(),
    }))
}
