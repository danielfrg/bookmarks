use app::models::{Bookmark, Tag};
use app::services::search;
use laravel::http::client;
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
            json!({ "q": "", "filter": "all", "sort": "added_desc", "page": 1, "saved": null }),
        )
        .has_count("bookmarks", 0)
        .equals("total", 0);
}

#[laravel::test]
async fn the_list_page_reads_its_filters_from_the_url(app: Application) {
    app.get("/?q=rust%20%23web&filter=unread&sort=title_asc")
        .await
        .assert_inertia()
        .equals(
            "filters",
            json!({ "q": "rust #web", "filter": "unread", "sort": "title_asc", "page": 1, "saved": null }),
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
            json!({ "q": "", "filter": "all", "sort": "added_desc", "page": 1, "saved": null }),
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
async fn unknown_paths_are_not_pages(app: Application) {
    app.get("/nope").await.assert_status(404);
    app.get("/bookmarks").await.assert_status(405);
    app.get("/bookmarks/1").await.assert_status(405);
    app.get("/tags/1").await.assert_status(405);
}

#[laravel::test]
async fn the_list_page_shows_bookmarks(app: Application) -> laravel::Result<()> {
    let first = Bookmark::factory().create().await?;
    app.travel(1.minute());
    let tags = Tag::factory().count(2).create().await?;
    let tagged = Bookmark::factory().has(Bookmark::tags, &tags).create().await?;
    app.travel(1.minute());
    let last = Bookmark::factory().unread().create().await?;

    let mut names: Vec<&str> = tags.iter().map(|tag| tag.name.as_str()).collect();
    names.sort_unstable();

    app.get("/")
        .await
        .assert_ok()
        .assert_inertia()
        .component("Bookmarks/Index")
        .equals("total", 3)
        .equals("page_size", 30)
        .has_count("bookmarks", 3)
        .equals("bookmarks.0.id", last.id)
        .equals("bookmarks.0.unread", true)
        .equals("bookmarks.1.id", tagged.id)
        .equals("bookmarks.1.tags", json!(names))
        .equals("bookmarks.2.id", first.id)
        .equals("bookmarks.2.url", first.url.as_str())
        .has("bookmarks.2.date_added")
        .has_count("tags", 2)
        .equals("tags.0.name", names[0])
        .equals("tags.0.count", 1);

    Ok(())
}

#[laravel::test]
async fn the_list_page_is_paged(app: Application) -> laravel::Result<()> {
    Bookmark::factory().count(31).create().await?;

    app.get("/")
        .await
        .assert_inertia()
        .equals("total", 31)
        .has_count("bookmarks", 30);
    app.get("/?page=2")
        .await
        .assert_ok()
        .assert_inertia()
        .equals("total", 31)
        .equals("filters.page", 2)
        .has_count("bookmarks", 1);

    Ok(())
}

#[laravel::test]
async fn a_page_past_the_end_redirects_to_the_last_page(app: Application) -> laravel::Result<()> {
    app.get("/?page=3").await.assert_redirect_to("/");

    Bookmark::factory().count(31).create().await?;

    app.get("/?page=9&sort=title_asc")
        .await
        .assert_redirect_to("/?sort=title_asc&page=2");
    app.get("/?page=9&q=rust%20%23web&filter=unread")
        .await
        .assert_redirect_to("/?q=rust+%23web&filter=unread");

    Ok(())
}

#[laravel::test]
async fn the_list_page_filters_unread_and_sorts(app: Application) -> laravel::Result<()> {
    let banana = Bookmark::factory()
        .state(|bookmark, _| bookmark.title("banana"))
        .create()
        .await?;
    app.travel(1.minute());
    let apple = Bookmark::factory()
        .unread()
        .state(|bookmark, _| bookmark.title("Apple"))
        .create()
        .await?;

    app.get("/?filter=unread")
        .await
        .assert_inertia()
        .equals("total", 1)
        .has_count("bookmarks", 1)
        .equals("bookmarks.0.id", apple.id);
    app.get("/?sort=title_asc")
        .await
        .assert_inertia()
        .equals("bookmarks.0.id", apple.id)
        .equals("bookmarks.1.id", banana.id);
    app.get("/?sort=added_asc")
        .await
        .assert_inertia()
        .equals("bookmarks.0.id", banana.id);

    Ok(())
}

#[laravel::test]
async fn no_dialog_is_open_by_default(app: Application) {
    app.get("/")
        .await
        .assert_inertia()
        .equals("viewing", json!(null))
        .equals("editing", json!(null))
        .equals("draft", json!(null));
}

#[laravel::test]
async fn view_and_edit_add_the_opened_bookmark(app: Application) -> laravel::Result<()> {
    let tag = Tag::factory().create().await?;
    let bookmark = Bookmark::factory().has(Bookmark::tags, &tag).create().await?;

    app.get(format!("/?view={}", bookmark.id))
        .await
        .assert_ok()
        .assert_inertia()
        .equals("viewing.id", bookmark.id)
        .equals("viewing.bookmark.id", bookmark.id)
        .equals("viewing.bookmark.tags", json!([tag.name]))
        .equals("editing", json!(null));

    app.get(format!("/?edit={}", bookmark.id))
        .await
        .assert_inertia()
        .equals("editing.bookmark.url", bookmark.url.as_str())
        .equals("viewing", json!(null));

    Ok(())
}

#[laravel::test]
async fn opening_a_missing_bookmark_is_reported_in_props(app: Application) {
    app.get("/?view=999").await.assert_ok().assert_inertia().equals(
        "viewing",
        json!({ "id": 999, "bookmark": null, "archives": [], "reader": null }),
    );
    app.get("/?edit=999").await.assert_ok().assert_inertia().equals(
        "editing",
        json!({ "id": 999, "bookmark": null, "archives": [], "reader": null }),
    );
    app.get("/?view=abc")
        .await
        .assert_ok()
        .assert_inertia()
        .equals("viewing", json!(null));
}

#[laravel::test]
async fn new_adds_a_draft(app: Application) -> laravel::Result<()> {
    let _http = client::fake().with(
        "example.com/*",
        "<html><head><title>Fetched title</title><meta name=\"description\" content=\"Fetched description\"></head></html>",
    );
    app.get("/?new=1")
        .await
        .assert_inertia()
        .equals("draft.url", "")
        .equals("draft.existing", json!(null))
        .equals("draft.metadata.title", "");

    app.get("/?new=1&url=https://example.com/a&title=A%20%26%20B")
        .await
        .assert_inertia()
        .equals("draft.url", "https://example.com/a")
        .equals("draft.title", "A & B")
        .equals("draft.existing", json!(null))
        .equals("draft.metadata.title", "Fetched title")
        .equals("draft.metadata.description", "Fetched description");

    let bookmark = Bookmark::factory()
        .state(|bookmark, _| {
            bookmark
                .url("https://example.com/a")
                .url_normalized("https://example.com/a")
        })
        .create()
        .await?;

    app.get("/?new=1&url=https://EXAMPLE.com/a/")
        .await
        .assert_inertia()
        .equals("draft.url", "https://EXAMPLE.com/a/")
        .equals("draft.existing.id", bookmark.id);
    app.get("/?url=https://example.com/a")
        .await
        .assert_inertia()
        .equals("draft.existing.id", bookmark.id);

    Ok(())
}

#[laravel::test]
async fn a_partial_reload_of_a_dialog_skips_the_list(app: Application) -> laravel::Result<()> {
    let _http = client::fake();
    Bookmark::factory().count(2).create().await?;

    let page = app.get("/?new=1&url=https://example.com/a").await.assert_inertia();

    page.reload_only(&["draft"])
        .await
        .has("draft")
        .missing("bookmarks")
        .missing("tags");

    Ok(())
}

#[laravel::test]
async fn the_tags_page_lists_tags_with_counts(app: Application) -> laravel::Result<()> {
    let tags = Tag::factory().count(2).create().await?;
    Bookmark::factory().has(Bookmark::tags, &tags[0]).create().await?;

    let mut expected: Vec<_> = tags
        .iter()
        .map(|tag| json!({ "id": tag.id, "name": tag.name, "count": u64::from(tag.id == tags[0].id) }))
        .collect();
    expected.sort_by_key(|tag| tag["name"].as_str().unwrap().to_owned());

    app.get("/tags").await.assert_inertia().equals("tags", json!(expected));

    Ok(())
}

#[laravel::test]
async fn the_list_page_searches(app: Application) -> laravel::Result<()> {
    let tag = Tag::factory().create().await?;
    let tagged = Bookmark::factory().has(Bookmark::tags, &tag).create().await?;
    let titled = Bookmark::factory()
        .state(|bookmark, _| bookmark.title("Findable thing"))
        .create()
        .await?;
    Bookmark::factory().create().await?;
    search::rebuild().await?;

    app.get(format!("/?q=%23{}", tag.name))
        .await
        .assert_ok()
        .assert_inertia()
        .equals("total", 1)
        .has_count("bookmarks", 1)
        .equals("bookmarks.0.id", tagged.id)
        .equals("search_error", json!(null));
    app.get("/?q=findable")
        .await
        .assert_inertia()
        .equals("total", 1)
        .equals("bookmarks.0.id", titled.id);
    app.get("/?q=zzz")
        .await
        .assert_ok()
        .assert_inertia()
        .equals("total", 0)
        .has_count("bookmarks", 0);

    Ok(())
}

#[laravel::test]
async fn a_search_is_paged_within_its_results(app: Application) -> laravel::Result<()> {
    Bookmark::factory()
        .count(31)
        .state(|bookmark, _| bookmark.title("Same word"))
        .create()
        .await?;
    Bookmark::factory()
        .count(5)
        .state(|bookmark, _| bookmark.title("Other"))
        .create()
        .await?;
    search::rebuild().await?;

    app.get("/?q=word&page=2")
        .await
        .assert_ok()
        .assert_inertia()
        .equals("total", 31)
        .has_count("bookmarks", 1);
    app.get("/?q=word&page=3").await.assert_redirect_to("/?q=word&page=2");

    Ok(())
}

#[laravel::test]
async fn a_malformed_search_is_reported_and_finds_nothing(app: Application) -> laravel::Result<()> {
    Bookmark::factory().count(2).create().await?;

    app.get("/?q=a%20and")
        .await
        .assert_ok()
        .assert_inertia()
        .equals(
            "search_error",
            "The search is not valid: unexpected end of query at position 5.",
        )
        .equals("total", 0)
        .has_count("bookmarks", 0)
        .equals("filters.q", "a and");

    Ok(())
}

#[laravel::test(app = unnamed)]
async fn the_page_is_titled_bookmarks_when_no_name_is_configured(app: Application) {
    app.get("/")
        .await
        .assert_ok()
        .assert_see(">Bookmarks</title>")
        .assert_dont_see("Laravel");
}

/// The app as it runs without `APP_NAME`, where the framework falls back to its own name.
fn unnamed() -> Application {
    app::testing::configure().with_env("APP_NAME", "Laravel").create()
}
