use laravel::prelude::*;

use crate::actions::saved_searches;
use crate::http::requests::SavedSearchOrder;

pub async fn store(Valid(input): Valid<SavedSearchOrder>) -> laravel::Result<Redirect> {
    saved_searches::reorder(&input.ids).await?;

    Ok(Redirect::to("/saved"))
}
