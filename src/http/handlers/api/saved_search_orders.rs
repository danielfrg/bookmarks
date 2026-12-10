use laravel::http::NoContent;
use laravel::prelude::*;

use crate::actions::saved_searches;
use crate::http::requests::SavedSearchOrder;

pub async fn store(Valid(input): Valid<SavedSearchOrder>) -> laravel::Result<NoContent> {
    saved_searches::reorder(&input.ids).await?;

    Ok(NoContent)
}
