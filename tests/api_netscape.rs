use app::jobs::{CapturePage, FetchMetadata};
use laravel::http::client::Attachment;
use laravel::queue;
use laravel::testing::TestResponse;
use laravel::testing::prelude::*;

mod common;
use common::Api;

const FILE: &str = r#"<!DOCTYPE NETSCAPE-Bookmark-file-1>
<DL><p>
<DT><A HREF="https://example.com/a" ADD_DATE="1700000000" LAST_MODIFIED="1700000500" TOREAD="1" TAGS="rust,web">First</A>
<DD>About the first[bookmarks-notes]My notes[/bookmarks-notes]
<DT><A HREF="https://example.com/b">Second</A>
<DT><A HREF="javascript:alert(1)">A bookmarklet</A>
<DT><A HREF="not a url">Broken</A>
</DL><p>
"#;

fn file(contents: &str) -> Attachment {
    Attachment::from_data(contents.as_bytes().to_vec(), "bookmarks.html").mime("text/html")
}

async fn import(api: &Api<'_>, contents: &str) -> TestResponse {
    api.post("/api/import/netscape").attach("file", file(contents)).await
}

#[laravel::test]
async fn an_import_creates_bookmarks_and_skips_what_is_not_one(app: Application) {
    let api = Api::new(&app).await;
    let queue = queue::fake();

    import(&api, FILE)
        .await
        .assert_ok()
        .assert_exact_json(json!({ "created": 2, "updated": 0, "skipped": 2 }));

    api.get("/api/bookmarks?sort=added_asc").await.assert_json(json!({
        "count": 2,
        "results": [
            {
                "url": "https://example.com/a",
                "title": "First",
                "description": "About the first",
                "notes": "My notes",
                "tags": ["rust", "web"],
                "unread": true,
                "date_added": "2023-11-14T22:13:20Z",
                "date_modified": "2023-11-14T22:21:40Z",
            },
            { "url": "https://example.com/b", "title": "Second", "tags": [], "unread": false },
        ],
    }));
    api.get("/api/bookmarks?q=notes")
        .await
        .assert_json(json!({ "count": 1 }));

    queue.assert_pushed_times::<FetchMetadata>(2);
    queue.assert_not_pushed::<CapturePage>();
}

#[laravel::test]
async fn importing_over_a_bookmark_adds_to_it(app: Application) {
    let api = Api::new(&app).await;
    let before = api
        .post("/api/bookmarks?capture=none")
        .json(json!({
            "url": "https://example.com/a",
            "title": "Mine",
            "description": "Kept",
            "notes": "Kept notes",
            "tags": ["mine"],
            "unread": true,
        }))
        .await
        .json();
    app.travel(1.hour());

    let again = r#"<DL><DT><A HREF="https://example.com/a/" ADD_DATE="1700000000" TOREAD="0" TAGS="web"></A></DL>"#;
    import(&api, again)
        .await
        .assert_exact_json(json!({ "created": 0, "updated": 1, "skipped": 0 }));

    api.get(format!("/api/bookmarks/{}", before["id"]))
        .await
        .assert_json(json!({
            "title": "Mine",
            "description": "Kept",
            "notes": "Kept notes",
            "tags": ["mine", "web"],
            "unread": true,
            "date_added": before["date_added"],
        }));
}

#[laravel::test]
async fn an_import_needs_a_file(app: Application) {
    let api = Api::new(&app).await;

    api.post("/api/import/netscape")
        .await
        .assert_unprocessable()
        .assert_invalid(&["file"]);

    import(&api, "<p>Nothing here</p>")
        .await
        .assert_exact_json(json!({ "created": 0, "updated": 0, "skipped": 0 }));
}

#[laravel::test]
async fn an_export_can_be_imported_again(app: Application) {
    let api = Api::new(&app).await;
    api.post("/api/bookmarks?capture=none")
        .json(json!({
            "url": "https://example.com/a?x=1&y=2",
            "title": "Tom & <Jerry>",
            "description": "A \"description\"",
            "notes": "Line one\nLine <two>",
            "tags": ["rust", "web"],
            "unread": true,
        }))
        .await
        .assert_created();
    app.travel(1.minute());
    api.post("/api/bookmarks?capture=none")
        .json(json!({ "url": "https://example.com/untitled" }))
        .await
        .assert_created();
    let before = api.get("/api/bookmarks?sort=added_asc").await.json();

    let export = api.get("/api/export/netscape").await;
    export
        .assert_ok()
        .assert_header("content-disposition", "attachment; filename=\"bookmarks.html\"");
    let html = export.text();
    assert!(html.starts_with("<!DOCTYPE NETSCAPE-Bookmark-file-1>"), "{html}");
    assert!(html.contains(">Tom &amp; &lt;Jerry&gt;</A>"), "{html}");
    assert!(html.contains(">https://example.com/untitled</A>"), "{html}");

    for bookmark in before["results"].as_array().unwrap() {
        api.delete(format!("/api/bookmarks/{}", bookmark["id"]))
            .await
            .assert_no_content();
    }
    import(&api, &html)
        .await
        .assert_exact_json(json!({ "created": 2, "updated": 0, "skipped": 0 }));

    let after = api.get("/api/bookmarks?sort=added_asc").await.json();
    for (was, is) in before["results"]
        .as_array()
        .unwrap()
        .iter()
        .zip(after["results"].as_array().unwrap())
    {
        for field in ["url", "description", "notes", "tags", "unread"] {
            assert_eq!(was[field], is[field], "{field}");
        }
        // The format keeps dates to the second.
        for field in ["date_added", "date_modified"] {
            assert_eq!(
                was[field].as_str().unwrap()[..19],
                is[field].as_str().unwrap()[..19],
                "{field}"
            );
        }
    }
    assert_eq!(after["results"][0]["title"], "Tom & <Jerry>");
    // An empty title is exported as the URL, so that is what comes back.
    assert_eq!(after["results"][1]["title"], "https://example.com/untitled");
}
