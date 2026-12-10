mod handle_inertia_requests;

use laravel::http::{Next, middleware};
use laravel::prelude::*;

use crate::actions::tokens;

pub use handle_inertia_requests::HandleInertiaRequests;

// Bookmarked sites must never learn which page linked to them. Requests to the app itself keep
// the referrer, because a failed form redirects "back" to it...
#[middleware]
pub async fn referrer_policy(request: Request, next: Next) -> Response {
    let response = next.run(request).await;

    if response.headers().contains_key("referrer-policy") {
        return response;
    }

    response.with_header("referrer-policy", "same-origin")
}

/// Every `/api` request must carry a current API token, as `Authorization: Bearer <token>` or
/// `Token <token>`. Any other scheme (such as a proxy's `Basic`) is not a token.
#[middleware]
pub async fn require_api_token(request: Request, next: Next) -> laravel::Result<Response> {
    let Some(token) = presented_token(&request) else {
        laravel::abort!(401, "An API token is required.");
    };
    if tokens::verify(token).await?.is_none() {
        laravel::abort!(401, "The API token is not valid.");
    }

    Ok(next.run(request).await)
}

fn presented_token(request: &Request) -> Option<&str> {
    let (scheme, token) = request.header("authorization")?.trim().split_once(' ')?;
    if !scheme.eq_ignore_ascii_case("bearer") && !scheme.eq_ignore_ascii_case("token") {
        return None;
    }

    Some(token.trim())
}
