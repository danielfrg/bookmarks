use laravel::http::middleware::LimitUploads;
use laravel::prelude::*;

use crate::http::handlers::api::netscape_exports;
use crate::http::handlers::{
    archives, bookmarks, bulk_actions, captures, netscape_imports, reader_extractions, saved_search_orders,
    saved_searches, settings, tags, tokens,
};

pub fn routes(route: &mut Router, uploads: LimitUploads) {
    route.get("/", bookmarks::index);
    route.post("/bookmarks", bookmarks::store);
    route.post("/bookmarks/bulk", bulk_actions::store);
    route.patch("/bookmarks/{bookmark}", bookmarks::update);
    route.delete("/bookmarks/{bookmark}", bookmarks::destroy);
    route
        .post("/bookmarks/{bookmark}/archives", archives::store)
        .middleware(uploads);
    route.delete("/archives/{archive}", archives::destroy);
    route.post("/bookmarks/{bookmark}/capture", captures::store);
    route.post("/bookmarks/{bookmark}/reader/extract", reader_extractions::store);

    route.get("/tags", tags::index);
    route.patch("/tags/{tag}", tags::update);
    route.delete("/tags/{tag}", tags::destroy);

    route.get("/saved", saved_searches::index);
    route.post("/saved-searches", saved_searches::store);
    route.post("/saved-searches/reorder", saved_search_orders::store);
    route.put("/saved-searches/{saved_search}", saved_searches::update);
    route.delete("/saved-searches/{saved_search}", saved_searches::destroy);
    route.redirect("/settings", "/settings/general");
    route.get("/settings/{section}", settings::show);
    route.patch("/settings/{section}", settings::update);
    route
        .post("/import/netscape", netscape_imports::store)
        .middleware(uploads);
    route.get("/export/netscape", netscape_exports::show);
    route.post("/tokens", tokens::store);
    route.delete("/tokens/{api_token}", tokens::destroy);

    route.fallback(async || laravel::abort(404));
}
