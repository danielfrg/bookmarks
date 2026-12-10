use laravel::http::{Created, NoContent};
use laravel::prelude::*;

use crate::actions::saved_searches;
use crate::http::requests::SavedSearchInput;
use crate::http::resources::SavedSearchResource;
use crate::models::SavedSearch;

pub async fn index() -> laravel::Result<Json<Vec<SavedSearchResource>>> {
    Ok(Json(in_order().await?))
}

pub async fn store(Valid(input): Valid<SavedSearchInput>) -> laravel::Result<Created<SavedSearchResource>> {
    let saved = saved_searches::create(input.into_attributes()?).await?;

    Ok(Created(saved.into()))
}

pub async fn show(saved_search: SavedSearch) -> Json<SavedSearchResource> {
    Json(saved_search.into())
}

pub async fn update(
    saved_search: SavedSearch,
    Valid(input): Valid<SavedSearchInput>,
) -> laravel::Result<Json<SavedSearchResource>> {
    let saved = saved_searches::update(saved_search, input.into_attributes()?).await?;

    Ok(Json(saved.into()))
}

pub async fn destroy(saved_search: SavedSearch) -> laravel::Result<NoContent> {
    saved_search.delete().await?;

    Ok(NoContent)
}

/// Every saved search in display order.
pub async fn in_order() -> laravel::Result<Vec<SavedSearchResource>> {
    let saved = SavedSearch::query()
        .order_by(SavedSearch::sort_order)
        .order_by(SavedSearch::id)
        .get()
        .await?;

    Ok(saved.into_iter().map(Into::into).collect())
}
