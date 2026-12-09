use laravel::testing::prelude::*;

#[laravel::test]
async fn the_list_page_renders_with_default_filters(app: Application) {
    app.get("/")
        .await
        .assert_ok()
        .assert_inertia()
        .component("Bookmarks/Index")
        .equals(
            "filters",
            json!({ "q": "", "filter": "all", "sort": "added_desc", "page": 1 }),
        )
        .has_count("bookmarks", 0)
        .equals("total", 0);
}

#[laravel::test]
async fn the_list_page_reads_its_filters_from_the_url(app: Application) {
    app.get("/?q=rust%20%23web&filter=unread&sort=title_asc&page=3")
        .await
        .assert_inertia()
        .equals(
            "filters",
            json!({ "q": "rust #web", "filter": "unread", "sort": "title_asc", "page": 3 }),
        );
}

#[laravel::test]
async fn invalid_filters_fall_back_to_defaults(app: Application) {
    app.get("/?filter=archived&sort=bogus&page=abc")
        .await
        .assert_ok()
        .assert_inertia()
        .equals(
            "filters",
            json!({ "q": "", "filter": "all", "sort": "added_desc", "page": 1 }),
        );

    app.get("/?page=0").await.assert_inertia().equals("filters.page", 1);
}

#[laravel::test]
async fn the_tags_page_renders(app: Application) {
    app.get("/tags")
        .await
        .assert_ok()
        .assert_inertia()
        .component("Tags/Index")
        .has_count("tags", 0);
}

#[laravel::test]
async fn the_saved_searches_page_renders(app: Application) {
    app.get("/saved")
        .await
        .assert_ok()
        .assert_inertia()
        .component("SavedSearches/Index")
        .has_count("saved_searches", 0);
}

#[laravel::test]
async fn each_settings_section_renders(app: Application) {
    for section in ["general", "metadata", "auto-tagging", "import-export", "api"] {
        app.get(format!("/settings/{section}"))
            .await
            .assert_ok()
            .assert_inertia()
            .component("Settings/Show")
            .equals("section", section);
    }
}

#[laravel::test]
async fn settings_redirects_to_the_general_section(app: Application) {
    app.get("/settings").await.assert_redirect_to("/settings/general");
}

#[laravel::test]
async fn unknown_settings_sections_are_not_found(app: Application) {
    app.get("/settings/nope").await.assert_status(404);
}

#[laravel::test]
async fn unknown_paths_are_not_found(app: Application) {
    app.get("/nope").await.assert_status(404);
    app.get("/tags/1").await.assert_status(404);
}
