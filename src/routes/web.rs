use laravel::prelude::*;

use crate::http::handlers::{bookmarks, saved_searches, settings, tags};

pub fn routes(route: &mut Router) {
    route.get("/", bookmarks::index);
    route.get("/tags", tags::index);
    route.get("/saved", saved_searches::index);
    route.redirect("/settings", "/settings/general");
    route.get("/settings/{section}", settings::show);

    route.fallback(async || laravel::abort(404));
}
