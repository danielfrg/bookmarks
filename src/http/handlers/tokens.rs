use laravel::inertia;
use laravel::prelude::*;
use serde_json::json;

use crate::actions::tokens;
use crate::http::requests::NewToken;
use crate::models::ApiToken;

pub async fn store(Valid(input): Valid<NewToken>) -> laravel::Result<Redirect> {
    let created = tokens::create(&input.name).await?;

    // The only time the token itself leaves the server: once, with the next page...
    inertia::flash(
        "created_token",
        json!({ "name": created.token.name, "token": created.plaintext }),
    )?;

    Ok(Redirect::to("/settings/api"))
}

pub async fn destroy(api_token: ApiToken) -> laravel::Result<Redirect> {
    api_token.delete().await?;

    Ok(Redirect::to("/settings/api"))
}
