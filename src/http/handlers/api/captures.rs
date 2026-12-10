use laravel::prelude::*;

use crate::jobs::CapturePage;
use crate::models::Bookmark;

/// Requests a new basic capture of the bookmark's page; it happens in the background.
pub async fn store(bookmark: Bookmark) -> laravel::Result<StatusCode> {
    CapturePage {
        bookmark_id: bookmark.id,
    }
    .dispatch()
    .await?;

    Ok(StatusCode::ACCEPTED)
}
