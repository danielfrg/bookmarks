use laravel::http::StatusCode;
use laravel::prelude::*;

use crate::mcp;

/// One JSON-RPC message in, its answer out. A notification has no answer.
pub async fn store(request: Request) -> Response {
    let body = request.content().map(|bytes| bytes.as_ref()).unwrap_or_default();

    match mcp::handle(body).await {
        Some(answer) => Json(answer).into_response(),
        None => StatusCode::ACCEPTED.into_response(),
    }
}
