use laravel::prelude::*;

use crate::http::handlers::api::{bookmark_checks, bookmarks, tags};

pub fn routes(route: &mut Router) {
    route.get("/bookmarks", bookmarks::index);
    route.post("/bookmarks", bookmarks::store);
    route.get("/bookmarks/check", bookmark_checks::show);
    route.get("/bookmarks/{bookmark}", bookmarks::show);
    route.patch("/bookmarks/{bookmark}", bookmarks::update);
    route.delete("/bookmarks/{bookmark}", bookmarks::destroy);

    route.get("/tags", tags::index);
    route.patch("/tags/{tag}", tags::update);
    route.delete("/tags/{tag}", tags::destroy);
}
