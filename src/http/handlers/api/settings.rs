use laravel::prelude::*;

use crate::actions::settings;
use crate::http::requests::EditSettings;
use crate::http::resources::SettingsResource;
use crate::models::Settings;

pub async fn show() -> laravel::Result<Json<SettingsResource>> {
    Ok(Json(Settings::current().await?.into()))
}

pub async fn update(Valid(input): Valid<EditSettings>) -> laravel::Result<Json<SettingsResource>> {
    Ok(Json(settings::update(input.into_changes()).await?.into()))
}
