use laravel::http::NoContent;
use laravel::prelude::*;

use crate::actions::tags;
use crate::http::requests::RenameTag;
use crate::http::resources::TagResource;
use crate::models::Tag;

pub async fn index() -> laravel::Result<Json<Vec<TagResource>>> {
    let tags = Tag::query()
        .with_count(Tag::bookmarks)
        .order_by(Tag::name)
        .get()
        .await?;

    Ok(Json(tags.into_iter().map(Into::into).collect()))
}

pub async fn update(tag: Tag, Valid(input): Valid<RenameTag>) -> laravel::Result<Json<TagResource>> {
    let name = input.single_name()?;

    let renamed = tags::rename(tag, &name).await?;
    let tag = Tag::query().with_count(Tag::bookmarks).find_or_fail(renamed.id).await?;

    Ok(Json(tag.into()))
}

pub async fn destroy(tag: Tag) -> laravel::Result<NoContent> {
    tags::delete(tag).await?;

    Ok(NoContent)
}
