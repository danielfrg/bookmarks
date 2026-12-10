use laravel::prelude::*;

use crate::http::handlers::mcp;
use crate::http::middleware::protect_mcp;

/// For agents, not browsers: no session, no CSRF.
pub fn routes(route: &mut Router) {
    route.post("/mcp", mcp::store).middleware(protect_mcp);
}
