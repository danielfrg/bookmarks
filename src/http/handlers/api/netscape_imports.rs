use laravel::prelude::*;

use crate::actions::netscape::{self, Imported};
use crate::http::requests::NetscapeFile;

pub async fn store(Valid(input): Valid<NetscapeFile>) -> laravel::Result<Json<Imported>> {
    Ok(Json(netscape::import(&input.contents().await?).await?))
}
