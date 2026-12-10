use laravel::head::{self, Head};
use laravel::inertia::{self, Page, props};
use laravel::prelude::*;
use serde::{Deserialize, Serialize};

use crate::actions::settings;
use crate::http::requests::EditSettings;
use crate::http::resources::{SettingsResource, TokenResource};
use crate::models::{ApiToken, Settings};

#[derive(Clone, Copy, PartialEq, Eq, Serialize, Deserialize)]
#[serde(rename_all = "kebab-case")]
pub enum Section {
    General,
    Metadata,
    AutoTagging,
    ImportExport,
    Api,
}

impl Section {
    const fn slug(self) -> &'static str {
        match self {
            Self::General => "general",
            Self::Metadata => "metadata",
            Self::AutoTagging => "auto-tagging",
            Self::ImportExport => "import-export",
            Self::Api => "api",
        }
    }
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
            settings => SettingsResource::from(Settings::current().await?),
            if let Some(tokens) = tokens {
                tokens,
            }
        },
    ))
}

/// Saves the settings sent from a section, and returns to it.
pub async fn update(Params(section): Params<Section>, Valid(input): Valid<EditSettings>) -> laravel::Result<Redirect> {
    settings::update(input.into_changes()).await?;

    Ok(Redirect::to(format!("/settings/{}", section.slug())))
}

async fn tokens() -> laravel::Result<Vec<TokenResource>> {
    let tokens = ApiToken::query()
        .order_by(ApiToken::created_at.desc())
        .order_by(ApiToken::id.desc())
        .get()
        .await?;

    Ok(tokens.into_iter().map(Into::into).collect())
}
