use laravel::prelude::*;

use crate::jobs::ExtractReaderText;
use crate::models::Bookmark;

/// Requests that the bookmark's reader text be extracted again; it happens in the background.
pub async fn store(bookmark: Bookmark) -> laravel::Result<StatusCode> {
    ExtractReaderText {
        bookmark_id: bookmark.id,
    }
    .dispatch()
    .await?;

    Ok(StatusCode::ACCEPTED)
}
