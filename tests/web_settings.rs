use app::models::{Bookmark, Settings};
use app::services::search;
use laravel::http::client::{self, Attachment};
use laravel::testing::prelude::*;

#[laravel::test]
async fn every_section_gets_the_settings(app: Application) {
    for section in ["general", "metadata", "auto-tagging", "import-export", "api"] {
        app.get(format!("/settings/{section}"))
            .await
            .assert_ok()
            .assert_inertia()
            .component("Settings/Show")
            .equals("section", section)
            .equals("settings.items_per_page", 30)
            .equals("settings.default_unread", false)
            .equals("settings.favicons_enabled", true)
            .equals("settings.auto_tag_rules", "");
    }
}

#[laravel::test]
async fn saving_a_setting_returns_to_its_section(app: Application) -> laravel::Result<()> {
    app.patch("/settings/metadata")
        .form(json!({ "previews_enabled": false }))
        .await
        .assert_redirect_to("/settings/metadata");
    app.patch("/settings/auto-tagging")
        .form(json!({ "auto_tag_rules": "example.com news" }))
        .await
        .assert_redirect_to("/settings/auto-tagging");

    let settings = Settings::current().await?;
    assert!(!settings.previews_enabled);
    assert!(settings.favicons_enabled);
    assert_eq!(settings.auto_tag_rules, "example.com news");

    Ok(())
}

#[laravel::test]
async fn an_invalid_setting_is_an_error_on_its_field(app: Application) {
    app.patch("/settings/general")
        .from("/settings/general")
        .form(json!({ "items_per_page": 500 }))
        .await
        .assert_redirect_back_with_errors(&["items_per_page"]);
}

#[laravel::test]
async fn the_list_has_as_many_bookmarks_per_page_as_the_setting(app: Application) -> laravel::Result<()> {
    Bookmark::factory().count(12).create().await?;
    search::rebuild().await?;
    app.patch("/settings/general")
        .form(json!({ "items_per_page": 10 }))
        .await;

    app.get("/")
        .await
        .assert_inertia()
        .equals("page_size", 10)
        .equals("total", 12)
        .has_count("bookmarks", 10);
    app.get("/?page=2").await.assert_inertia().has_count("bookmarks", 2);

    Ok(())
}

#[laravel::test]
async fn the_add_form_starts_from_the_settings(app: Application) {
    let _http = client::fake().with("example.com/*", "<title>Page</title>");
    app.patch("/settings/general")
        .form(json!({ "default_unread": true }))
        .await;
    app.patch("/settings/auto-tagging")
        .form(json!({ "auto_tag_rules": "example.com news" }))
        .await;

    app.get("/?new=1&url=https://example.com/a")
        .await
        .assert_inertia()
        .equals("draft.default_unread", true)
        .equals("draft.auto_tags", json!(["news"]));
}

#[laravel::test]
async fn an_import_reports_what_it_did(app: Application) {
    let file = r#"<DL><DT><A HREF="https://example.com/a">One</A><DT><A HREF="ftp://example.com/b">Two</A></DL>"#;

    let response = app
        .post("/import/netscape")
        .attach(
            "file",
            Attachment::from_data(file.as_bytes().to_vec(), "bookmarks.html").mime("text/html"),
        )
        .follow_redirects()
        .await;

    response
        .assert_ok()
        .assert_inertia()
        .component("Settings/Show")
        .equals("section", "import-export")
        .flash("imported", json!({ "created": 1, "updated": 0, "skipped": 1 }));
    app.assert_database_count("bookmarks", 1).await;
}

#[laravel::test]
async fn the_export_is_a_download(app: Application) -> laravel::Result<()> {
    Bookmark::factory().count(2).create().await?;

    let export = app.get("/export/netscape").await;

    export
        .assert_ok()
        .assert_header("content-disposition", "attachment; filename=\"bookmarks.html\"");
    assert_eq!(export.text().matches("<DT><A HREF=").count(), 2);

    Ok(())
}
