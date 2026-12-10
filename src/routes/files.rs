use laravel::prelude::*;

use crate::http::handlers::{archive_downloads, archives, favicons, previews};

/// Stored files, served to the browser as untrusted content: no session, no CSRF.
pub fn routes(route: &mut Router) {
    route.get("/archives/{archive}", archives::show);
    route.get("/archives/{archive}/download", archive_downloads::show);
    route.get("/favicons/{name}", favicons::show);
    route.get("/previews/{name}", previews::show);
}
