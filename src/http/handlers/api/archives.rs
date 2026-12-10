use laravel::http::{Created, NoContent};
use laravel::prelude::*;

use crate::actions::archives;
use crate::http::requests::ArchiveUpload;
use crate::http::resources::ArchiveResource;
use crate::models::{Archive, Bookmark};

pub async fn index(bookmark: Bookmark) -> laravel::Result<Json<Vec<ArchiveResource>>> {
    Ok(Json(newest_first(&bookmark).await?))
}

pub async fn store(
    bookmark: Bookmark,
    Valid(input): Valid<ArchiveUpload>,
) -> laravel::Result<Created<ArchiveResource>> {
    let archive = archives::add(&bookmark, input.into_archive().await?).await?;

    Ok(Created(archive.into()))
}

pub async fn destroy(archive: Archive) -> laravel::Result<NoContent> {
    archives::delete(archive).await?;

    Ok(NoContent)
}

/// A bookmark's archives as the details list them.
pub async fn newest_first(bookmark: &Bookmark) -> laravel::Result<Vec<ArchiveResource>> {
    let archives = bookmark
        .archives()
        .order_by(Archive::created_at.desc())
        .order_by(Archive::id.desc())
        .get()
        .await?;

    Ok(archives.into_iter().map(Into::into).collect())
}
