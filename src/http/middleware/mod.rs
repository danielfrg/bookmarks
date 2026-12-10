mod handle_inertia_requests;

use laravel::http::{Next, middleware};
use laravel::prelude::*;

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
