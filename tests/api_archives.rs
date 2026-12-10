use app::models::Bookmark;
use laravel::http::client::Attachment;
use laravel::testing::prelude::*;

mod common;
use common::Api;

const PAGE: &str = "<!doctype html><html><head><title>Saved</title></head><body><p>Hello archive</p></body></html>";

fn html() -> Attachment {
    Attachment::from_data(PAGE.as_bytes().to_vec(), "page.html").mime("text/html; charset=utf-8")
}

async fn bookmark(api: &Api<'_>) -> i64 {
    api.post("/api/bookmarks?capture=none")
        .json(json!({ "url": "https://example.com/a", "title": "Findable" }))
        .await
        .json()["id"]
        .as_i64()
        .unwrap()
}

async fn upload(api: &Api<'_>, id: i64, source: &str) -> serde_json::Value {
    api.post(format!("/api/bookmarks/{id}/archives"))
        .form(json!({ "source": source }))
        .attach("file", html())
        .await
        .assert_created()
        .json()
}

#[laravel::test]
async fn an_uploaded_archive_is_stored_listed_and_served(app: Application) {
    let api = Api::new(&app).await;
    let id = bookmark(&api).await;

    let archive = upload(&api, id, "extension").await;
    let keys: Vec<&str> = archive.as_object().unwrap().keys().map(String::as_str).collect();
    assert_eq!(
        keys,
        [
            "id",
            "source",
            "content_type",
            "display_name",
            "file_size",
            "created_at",
            "view_url",
            "download_url"
        ]
    );
    assert_eq!(archive["source"], "extension");
    assert_eq!(archive["content_type"], "text/html");
    assert_eq!(archive["display_name"], "page.html");
    assert_eq!(archive["file_size"], PAGE.len());
    assert_eq!(archive["view_url"], format!("/archives/{}", archive["id"]));
    assert_eq!(archive["download_url"], format!("/archives/{}/download", archive["id"]));

    api.get(format!("/api/bookmarks/{id}/archives"))
        .await
        .assert_ok()
        .assert_json_count(1)
        .assert_json(json!([{ "id": archive["id"] }]));

    app.get(archive["view_url"].as_str().unwrap())
        .await
        .assert_ok()
        .assert_see("Hello archive")
        .assert_header("content-type", "text/html; charset=utf-8")
        .assert_header("content-security-policy", "sandbox allow-scripts")
        .assert_header("x-content-type-options", "nosniff")
        .assert_header("cache-control", "private, max-age=3600")
        .assert_header_missing("set-cookie");
    app.get(archive["download_url"].as_str().unwrap())
        .await
        .assert_ok()
        .assert_see("Hello archive")
        .assert_header(
            "content-disposition",
            &format!("attachment; filename=\"bookmark-{id}-{}.html\"", archive["id"]),
        )
        .assert_header("content-security-policy", "default-src 'none'; sandbox");
}

#[laravel::test]
async fn the_bookmark_reports_its_archives(app: Application) {
    let api = Api::new(&app).await;
    let _http = laravel::http::client::fake();
    let id = bookmark(&api).await;
    let path = format!("/api/bookmarks/{id}");

    api.get(&path)
        .await
        .assert_json(json!({ "archive_count": 0, "basic_capture_only": false, "latest_archive_url": "" }));
    assert_eq!(api.get("/api/bookmarks?q=!noarchive").await.json()["count"], 1);

    let basic = upload(&api, id, "server").await;
    api.get(&path).await.assert_json(json!({
        "archive_count": 1,
        "basic_capture_only": true,
        "latest_archive_url": basic["view_url"],
    }));
    assert_eq!(api.get("/api/bookmarks?q=!basic").await.json()["count"], 1);
    assert_eq!(api.get("/api/bookmarks?q=!noarchive").await.json()["count"], 0);
    api.get("/api/bookmarks/check?url=https://example.com/a")
        .await
        .assert_json(json!({ "basic_capture_only": true }));

    app.travel(1.minute());
    let full = upload(&api, id, "extension").await;
    api.get(&path).await.assert_json(json!({
        "archive_count": 2,
        "basic_capture_only": false,
        "latest_archive_url": full["view_url"],
    }));
    assert_eq!(api.get("/api/bookmarks?q=!basic").await.json()["count"], 0);
    api.get(format!("/api/bookmarks/{id}/archives"))
        .await
        .assert_json(json!([{ "id": full["id"] }, { "id": basic["id"] }]));
}

#[laravel::test]
async fn uploads_are_validated(app: Application) {
    let api = Api::new(&app).await;
    let id = bookmark(&api).await;
    let path = format!("/api/bookmarks/{id}/archives");

    api.post(&path)
        .form(json!({ "source": "upload" }))
        .await
        .assert_unprocessable();
    api.post(&path)
        .form(json!({ "source": "import" }))
        .attach("file", html())
        .await
        .assert_unprocessable();
    api.post(&path)
        .form(json!({ "source": "bogus" }))
        .attach("file", html())
        .await
        .assert_unprocessable();
    api.post("/api/bookmarks/999/archives")
        .attach("file", html())
        .await
        .assert_not_found();
    app.post(&path).attach("file", html()).await.assert_unauthorized();

    app.assert_database_count("archives", 0).await;
}

#[laravel::test]
async fn the_source_defaults_to_upload_and_the_type_is_sniffed(app: Application) {
    let api = Api::new(&app).await;
    let id = bookmark(&api).await;
    let path = format!("/api/bookmarks/{id}/archives");

    api.post(&path)
        .attach(
            "file",
            Attachment::from_data(PAGE.as_bytes().to_vec(), "C:\\Users\\me\\page.html"),
        )
        .await
        .assert_created()
        .assert_json(json!({ "source": "upload", "content_type": "text/html", "display_name": "page.html" }));
    api.post(&path)
        .attach("file", Attachment::from_data(b"%PDF-1.4 minimal".to_vec(), "doc"))
        .await
        .assert_created()
        .assert_json(json!({ "content_type": "application/pdf" }));
}

fn with_no_room_for_uploads() -> Application {
    app::testing::configure()
        .with_env("BOOKMARKS_MAX_UPLOAD_MB", "0")
        .create()
}

#[laravel::test(app = with_no_room_for_uploads)]
async fn an_archive_over_the_limit_is_refused(app: Application) {
    let api = Api::new(&app).await;
    let id = bookmark(&api).await;

    api.post(format!("/api/bookmarks/{id}/archives"))
        .attach("file", html())
        .await
        .assert_status(413);

    app.assert_database_count("archives", 0).await;
}

#[laravel::test]
async fn deleting_an_archive_removes_its_file(app: Application) {
    let api = Api::new(&app).await;
    let id = bookmark(&api).await;
    let archive = upload(&api, id, "extension").await;
    let view = archive["view_url"].as_str().unwrap().to_owned();

    api.delete(format!("/api/archives/{}", archive["id"]))
        .await
        .assert_no_content();

    app.get(&view).await.assert_not_found();
    api.get(format!("/api/bookmarks/{id}"))
        .await
        .assert_json(json!({ "archive_count": 0 }));
    api.delete(format!("/api/archives/{}", archive["id"]))
        .await
        .assert_not_found();
}

#[laravel::test]
async fn deleting_a_bookmark_removes_its_archives(app: Application) -> laravel::Result<()> {
    let api = Api::new(&app).await;
    let id = bookmark(&api).await;
    let archive = upload(&api, id, "extension").await;
    let stored = app::models::Archive::find_or_fail(archive["id"].as_i64().unwrap()).await?;
    let file = std::path::Path::new(app::testing::TEST_DATA_DIR)
        .join("archives")
        .join(&stored.file_name);
    assert!(file.exists());

    api.delete(format!("/api/bookmarks/{id}")).await.assert_no_content();

    assert!(!file.exists());
    app.assert_database_count("archives", 0).await;
    assert_eq!(Bookmark::query().count().await?, 0);

    Ok(())
}

#[laravel::test]
async fn a_missing_file_is_not_found(app: Application) -> laravel::Result<()> {
    let api = Api::new(&app).await;
    let id = bookmark(&api).await;
    let archive = upload(&api, id, "extension").await;
    let stored = app::models::Archive::find_or_fail(archive["id"].as_i64().unwrap()).await?;
    std::fs::remove_file(
        std::path::Path::new(app::testing::TEST_DATA_DIR)
            .join("archives")
            .join(&stored.file_name),
    )?;

    app.get(archive["view_url"].as_str().unwrap()).await.assert_not_found();
    app.get("/archives/999").await.assert_not_found();
    app.get("/archives/abc").await.assert_not_found();

    Ok(())
}
