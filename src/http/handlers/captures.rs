use laravel::inertia;
use laravel::prelude::*;

use crate::http::handlers::bookmarks::ListQuery;
use crate::jobs::CapturePage;
use crate::models::Bookmark;

pub async fn store(bookmark: Bookmark, Query(query): Query<ListQuery>) -> laravel::Result<Redirect> {
    CapturePage {
        bookmark_id: bookmark.id,
    }
    .dispatch()
    .await?;
    inertia::flash("notice", "Capture queued")?;

    Ok(query.redirect())
}
