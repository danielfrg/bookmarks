mod handle_inertia_requests;

use laravel::http::{Next, middleware};
use laravel::prelude::*;

use crate::actions::tokens;
use crate::config::bookmarks::Bookmarks;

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

/// Guards `/mcp`, which needs no token: it only answers on the hosts it is meant to be reached
/// at, never to a web page of another site, and a token that is sent anyway must be a real one.
#[middleware]
pub async fn protect_mcp(request: Request, next: Next) -> laravel::Result<Response> {
    let config = laravel::config();
    if !config.section::<Bookmarks>().allows_mcp_host(&request.host()) {
        laravel::abort!(403, "The MCP host is not allowed.");
    }
    if let Some(origin) = request.header("origin")
        && !same_authority(origin, &request.origin())
    {
        laravel::abort!(403, "The MCP origin is not allowed.");
    }
    if let Some(token) = presented_token(&request)
        && tokens::verify(token).await?.is_none()
    {
        laravel::abort!(401, "The API token is not valid.");
    }

    Ok(next.run(request).await.with_header("cache-control", "no-store"))
}

/// Whether two origins name the same host and port; the scheme may differ behind a proxy.
fn same_authority(origin: &str, other: &str) -> bool {
    let authority = |origin: &str| {
        let (scheme, rest) = origin.split_once("://")?;

        matches!(scheme, "http" | "https").then(|| rest.to_lowercase())
    };

    authority(origin).is_some_and(|origin| Some(origin) == authority(other))
}

fn presented_token(request: &Request) -> Option<&str> {
    let (scheme, token) = request.header("authorization")?.trim().split_once(' ')?;
    if !scheme.eq_ignore_ascii_case("bearer") && !scheme.eq_ignore_ascii_case("token") {
        return None;
    }

    Some(token.trim())
}
