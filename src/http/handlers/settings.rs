use laravel::head::{self, Head};
use laravel::inertia::{self, Page, props};
use laravel::prelude::*;
use serde::{Deserialize, Serialize};

use crate::http::resources::TokenResource;
use crate::models::ApiToken;

#[derive(Clone, Copy, PartialEq, Eq, Serialize, Deserialize)]
#[serde(rename_all = "kebab-case")]
pub enum Section {
    General,
    Metadata,
    AutoTagging,
    ImportExport,
    Api,
}

pub async fn show(Params(section): Params<Section>) -> laravel::Result<Page> {
    head::merge(Head::new().title("Settings"));

    let tokens = match section {
        Section::Api => Some(tokens().await?),
        _ => None,
    };

    Ok(inertia::render(
        "Settings/Show",
        props! {
            section,
            if let Some(tokens) = tokens {
                tokens,
            }
        },
    ))
}

async fn tokens() -> laravel::Result<Vec<TokenResource>> {
    let tokens = ApiToken::query()
        .order_by(ApiToken::created_at.desc())
        .order_by(ApiToken::id.desc())
        .get()
        .await?;

    Ok(tokens.into_iter().map(Into::into).collect())
}
