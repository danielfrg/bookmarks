use laravel::prelude::*;
use serde::Serialize;

use crate::actions::bulk;
use crate::http::requests::BulkRequest;

#[derive(Serialize)]
pub struct BulkResult {
    affected: u64,
}

pub async fn store(Valid(input): Valid<BulkRequest>) -> laravel::Result<Json<BulkResult>> {
    let (selection, action) = input.into_parts()?;

    let affected = bulk::run(selection, action).await?;

    Ok(Json(BulkResult { affected }))
}
