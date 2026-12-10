use laravel::prelude::*;

use crate::http::handlers::{bookmarks, saved_searches, settings, tags, tokens};

pub fn routes(route: &mut Router) {
    route.get("/", bookmarks::index);
    route.post("/bookmarks", bookmarks::store);
    route.patch("/bookmarks/{bookmark}", bookmarks::update);
    route.delete("/bookmarks/{bookmark}", bookmarks::destroy);

    route.get("/tags", tags::index);
    route.patch("/tags/{tag}", tags::update);
    route.delete("/tags/{tag}", tags::destroy);

    route.get("/saved", saved_searches::index);
    route.redirect("/settings", "/settings/general");
    route.get("/settings/{section}", settings::show);
    route.post("/tokens", tokens::store);
    route.delete("/tokens/{api_token}", tokens::destroy);

    route.fallback(async || laravel::abort(404));
}
