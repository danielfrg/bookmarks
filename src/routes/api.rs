use laravel::http::middleware::LimitUploads;
use laravel::prelude::*;

use crate::http::handlers::api::{
    archives, bookmark_checks, bookmarks, bulk_actions, captures, netscape_exports, netscape_imports,
    reader_extractions, reader_texts, saved_search_orders, saved_searches, settings, tags,
};

pub fn routes(route: &mut Router, uploads: LimitUploads) {
    route.get("/bookmarks", bookmarks::index);
    route.post("/bookmarks", bookmarks::store);
    route.get("/bookmarks/check", bookmark_checks::show);
    route.post("/bookmarks/bulk", bulk_actions::store);
    route.get("/bookmarks/{bookmark}", bookmarks::show);
    route.patch("/bookmarks/{bookmark}", bookmarks::update);
    route.delete("/bookmarks/{bookmark}", bookmarks::destroy);
    route.get("/bookmarks/{bookmark}/archives", archives::index);
    route
        .post("/bookmarks/{bookmark}/archives", archives::store)
        .middleware(uploads);
    route.delete("/archives/{archive}", archives::destroy);
    route.post("/bookmarks/{bookmark}/capture", captures::store);
    route.post("/bookmarks/{bookmark}/reader/extract", reader_extractions::store);
    route.get("/bookmarks/{bookmark}/reader", reader_texts::show);

    route.get("/tags", tags::index);
    route.patch("/tags/{tag}", tags::update);
    route.delete("/tags/{tag}", tags::destroy);

    route.get("/saved-searches", saved_searches::index);
    route.post("/saved-searches", saved_searches::store);
    route.post("/saved-searches/reorder", saved_search_orders::store);
    route.get("/saved-searches/{saved_search}", saved_searches::show);
    route.put("/saved-searches/{saved_search}", saved_searches::update);
    route.delete("/saved-searches/{saved_search}", saved_searches::destroy);

    route.get("/settings", settings::show);
    route.patch("/settings", settings::update);

    route
        .post("/import/netscape", netscape_imports::store)
        .middleware(uploads);
    route.get("/export/netscape", netscape_exports::show);
}
