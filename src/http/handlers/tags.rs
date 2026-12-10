use laravel::head::{self, Head};
use laravel::inertia::{self, Page, props};
use laravel::prelude::*;

use crate::actions::tags;
use crate::http::requests::RenameTag;
use crate::http::resources::TagResource;
use crate::models::Tag;

pub async fn index() -> laravel::Result<Page> {
    head::merge(Head::new().title("Tags"));

    let tags: Vec<TagResource> = Tag::query()
        .with_count(Tag::bookmarks)
        .order_by(Tag::name)
        .get()
        .await?
        .into_iter()
        .map(Into::into)
        .collect();

    Ok(inertia::render("Tags/Index", props! { tags }))
}

pub async fn update(tag: Tag, Valid(input): Valid<RenameTag>) -> laravel::Result<Redirect> {
    tags::rename(tag, &input.single_name()?).await?;

    Ok(Redirect::to("/tags"))
}

pub async fn destroy(tag: Tag) -> laravel::Result<Redirect> {
    tags::delete(tag).await?;

    Ok(Redirect::to("/tags"))
}
