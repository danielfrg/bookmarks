use laravel::head::{self, Head};
use laravel::inertia::{self, Page, props};
use laravel::prelude::*;

use crate::actions::saved_searches;
use crate::http::handlers::api::saved_searches::in_order;
use crate::http::requests::SavedSearchInput;
use crate::models::{SavedSearch, Tag};

pub async fn index() -> laravel::Result<Page> {
    head::merge(Head::new().title("Saved searches"));

    let saved_searches = in_order().await?;
    let tag_names: Vec<String> = Tag::query().order_by(Tag::name).pluck(Tag::name).await?;

    Ok(inertia::render(
        "SavedSearches/Index",
        props! { saved_searches, tag_names },
    ))
}

pub async fn store(Valid(input): Valid<SavedSearchInput>) -> laravel::Result<Redirect> {
    saved_searches::create(input.into_attributes()?).await?;

    Ok(Redirect::to("/saved"))
}

pub async fn update(saved_search: SavedSearch, Valid(input): Valid<SavedSearchInput>) -> laravel::Result<Redirect> {
    saved_searches::update(saved_search, input.into_attributes()?).await?;

    Ok(Redirect::to("/saved"))
}

pub async fn destroy(saved_search: SavedSearch) -> laravel::Result<Redirect> {
    saved_search.delete().await?;

    Ok(Redirect::to("/saved"))
}
