use laravel::inertia;
use laravel::prelude::*;

use crate::http::handlers::bookmarks::ListQuery;
use crate::jobs::ExtractReaderText;
use crate::models::Bookmark;

pub async fn store(bookmark: Bookmark, Query(query): Query<ListQuery>) -> laravel::Result<Redirect> {
    ExtractReaderText {
        bookmark_id: bookmark.id,
    }
    .dispatch()
    .await?;
    inertia::flash("notice", "Re-extract queued")?;

    Ok(query.redirect())
}
