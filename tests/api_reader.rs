use app::jobs::{CapturePage, ExtractReaderText, FetchMetadata};
use laravel::http::client::Attachment;
use laravel::queue;
use laravel::testing::prelude::*;

mod common;
use common::Api;

fn article() -> Attachment {
    let path = format!("{}/tests/fixtures/article.html", env!("CARGO_MANIFEST_DIR"));

    Attachment::from_data(std::fs::read(path).unwrap(), "article.html").mime("text/html")
}

async fn bookmark(api: &Api<'_>) -> i64 {
    api.post("/api/bookmarks?capture=none")
        .json(json!({ "url": "https://example.com/post", "title": "Post" }))
        .await
        .json()["id"]
        .as_i64()
        .unwrap()
}

#[laravel::test]
async fn saving_through_the_api_queues_the_work_it_asks_for(app: Application) {
    let api = Api::new(&app).await;
    let queue = queue::fake();

    api.post("/api/bookmarks")
        .json(json!({ "url": "https://example.com/a" }))
        .await
        .assert_created();
    queue.assert_pushed_times::<FetchMetadata>(1);
    queue.assert_pushed_times::<CapturePage>(1);

    api.post("/api/bookmarks?capture=none")
        .json(json!({ "url": "https://example.com/b" }))
        .await
        .assert_created();
    queue.assert_pushed_times::<FetchMetadata>(2);
    queue.assert_pushed_times::<CapturePage>(1);
}

#[laravel::test]
async fn capture_and_extraction_are_requested_and_run_later(app: Application) {
    let api = Api::new(&app).await;
    let id = bookmark(&api).await;
    let queue = queue::fake();

    api.post(format!("/api/bookmarks/{id}/capture"))
        .await
        .assert_status(202);
    queue.assert_pushed_where::<CapturePage>(|job| job.bookmark_id == id);

    api.post(format!("/api/bookmarks/{id}/reader/extract"))
        .await
        .assert_status(202);
    queue.assert_pushed_where::<ExtractReaderText>(|job| job.bookmark_id == id);

    api.post("/api/bookmarks/999/capture").await.assert_not_found();
    api.post("/api/bookmarks/999/reader/extract").await.assert_not_found();
    app.post(format!("/api/bookmarks/{id}/capture"))
        .await
        .assert_unauthorized();
}

#[laravel::test]
async fn reader_text_is_read_in_pages(app: Application) {
    let api = Api::new(&app).await;
    let id = bookmark(&api).await;
    let path = format!("/api/bookmarks/{id}/reader");

    api.get(&path).await.assert_ok().assert_json(json!({
        "status": "none",
        "error": "",
        "markdown": "",
        "offset": 0,
        "total_chars": 0,
        "next_offset": null,
        "word_count": 0,
        "extracted_at": null,
    }));
    api.get(format!("/api/bookmarks/{id}"))
        .await
        .assert_json(json!({ "reader_status": "none" }));

    api.post(format!("/api/bookmarks/{id}/archives"))
        .attach("file", article())
        .await
        .assert_created();
    app.job(ExtractReaderText { bookmark_id: id }).await.assert_succeeded();

    api.get(format!("/api/bookmarks/{id}"))
        .await
        .assert_json(json!({ "reader_status": "ok" }));
    let whole = api.get(&path).await.assert_ok().json();
    assert_eq!(whole["status"], "ok");
    assert_eq!(whole["next_offset"], json!(null));
    assert!(whole["extracted_at"].is_string());
    let total = whole["total_chars"].as_u64().unwrap();
    assert_eq!(whole["markdown"].as_str().unwrap().chars().count() as u64, total);

    // Read it in pages, as an agent does, and get the same text back.
    let mut offset = 0;
    let mut joined = String::new();
    loop {
        let page = api
            .get(format!("{path}?offset={offset}&max_chars=600"))
            .await
            .assert_ok()
            .json();
        let markdown = page["markdown"].as_str().unwrap();
        assert!(markdown.chars().count() <= 600);
        joined.push_str(markdown);
        match page["next_offset"].as_u64() {
            Some(next) => {
                assert!(markdown.ends_with("\n\n"), "pages end at a paragraph break");
                offset = next;
            }
            None => break,
        }
    }
    assert_eq!(joined, whole["markdown"].as_str().unwrap());

    api.get(format!("{path}?offset={}", total + 1))
        .await
        .assert_unprocessable()
        .assert_json_structure(json!({ "errors": { "offset": [] } }));
    api.get("/api/bookmarks/999/reader").await.assert_not_found();
    assert_eq!(
        api.get("/api/bookmarks?q=%22searchable%20memory%22").await.json()["count"],
        1
    );
}

#[laravel::test]
async fn bulk_actions_queue_background_work(app: Application) {
    let api = Api::new(&app).await;
    let id = bookmark(&api).await;
    let queue = queue::fake();

    for action in ["refresh_metadata", "capture", "extract"] {
        api.post("/api/bookmarks/bulk")
            .json(json!({ "ids": [id, 999], "action": action }))
            .await
            .assert_ok()
            .assert_json(json!({ "affected": 1 }));
    }

    queue.assert_pushed_where::<FetchMetadata>(|job| job.bookmark_id == id);
    queue.assert_pushed_where::<CapturePage>(|job| job.bookmark_id == id);
    queue.assert_pushed_where::<ExtractReaderText>(|job| job.bookmark_id == id);
}

#[laravel::test]
async fn the_web_ui_requests_the_same_work(app: Application) {
    let api = Api::new(&app).await;
    let id = bookmark(&api).await;
    let queue = queue::fake();

    app.post(format!("/bookmarks/{id}/capture?view={id}"))
        .from(&format!("/?view={id}"))
        .follow_redirects()
        .await
        .assert_inertia()
        .equals("viewing.id", id)
        .equals("viewing.reader", json!(null))
        .flash("notice", "Capture queued");
    queue.assert_pushed::<CapturePage>();

    app.post(format!("/bookmarks/{id}/reader/extract?view={id}"))
        .from(&format!("/?view={id}"))
        .await
        .assert_redirect_to(format!("/?view={id}"));
    queue.assert_pushed::<ExtractReaderText>();
}

#[laravel::test]
async fn the_reader_page_gets_the_text(app: Application) {
    let api = Api::new(&app).await;
    let id = bookmark(&api).await;
    api.post(format!("/api/bookmarks/{id}/archives"))
        .attach("file", article())
        .await
        .assert_created();
    app.job(ExtractReaderText { bookmark_id: id }).await.assert_succeeded();

    app.get(format!("/?read={id}"))
        .await
        .assert_ok()
        .assert_inertia()
        .equals("reading.id", id)
        .equals("reading.bookmark.id", id)
        .equals("reading.status", "ok")
        .satisfies("reading.markdown", |markdown: String| {
            markdown.contains("## Why readable text matters")
        })
        .satisfies("reading.word_count", |words: u64| words > 300);
    app.get(format!("/?view={id}"))
        .await
        .assert_inertia()
        .equals("viewing.reader.status", "ok")
        .missing("viewing.reader.markdown")
        .equals("reading", json!(null));
    app.get("/?read=999")
        .await
        .assert_ok()
        .assert_inertia()
        .equals("reading.bookmark", json!(null))
        .equals("reading.status", "none");
}
