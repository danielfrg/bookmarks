use laravel::testing::prelude::*;

mod common;
use common::Api;

async fn bookmark(api: &Api<'_>, url: &str, title: &str, tags: &[&str]) -> i64 {
    api.post("/api/bookmarks?capture=none")
        .json(json!({ "url": url, "title": title, "tags": tags }))
        .await
        .json()["id"]
        .as_i64()
        .unwrap()
}

async fn tags_of(api: &Api<'_>, id: i64) -> serde_json::Value {
    api.get(format!("/api/bookmarks/{id}")).await.json()["tags"].clone()
}

#[laravel::test]
async fn bulk_marks_read_and_unread_by_id(app: Application) {
    let api = Api::new(&app).await;
    let a = bookmark(&api, "https://a.test", "A", &[]).await;
    let b = bookmark(&api, "https://b.test", "B", &[]).await;
    let c = bookmark(&api, "https://c.test", "C", &[]).await;

    api.post("/api/bookmarks/bulk")
        .json(json!({ "ids": [a, b, 999], "action": "unread" }))
        .await
        .assert_ok()
        .assert_json(json!({ "affected": 2 }));
    assert_eq!(api.get("/api/bookmarks?unread=yes").await.json()["count"], 2);

    api.post("/api/bookmarks/bulk")
        .json(json!({ "ids": [a], "action": "read" }))
        .await
        .assert_json(json!({ "affected": 1 }));
    assert_eq!(api.get("/api/bookmarks?unread=yes").await.json()["count"], 1);
    let _ = c;
}

#[laravel::test]
async fn bulk_tags_and_untags(app: Application) {
    let api = Api::new(&app).await;
    let a = bookmark(&api, "https://a.test", "A", &["keep"]).await;
    let b = bookmark(&api, "https://b.test", "B", &[]).await;

    api.post("/api/bookmarks/bulk")
        .json(json!({ "ids": [a, b], "action": "tag", "tags": ["New, keep", "x"] }))
        .await
        .assert_json(json!({ "affected": 2 }));
    assert_eq!(tags_of(&api, a).await, json!(["keep", "new", "x"]));
    assert_eq!(tags_of(&api, b).await, json!(["keep", "new", "x"]));
    assert_eq!(api.get("/api/bookmarks?q=%23new").await.json()["count"], 2);

    api.post("/api/bookmarks/bulk")
        .json(json!({ "ids": [a, b], "action": "untag", "tags": ["KEEP", "missing"] }))
        .await
        .assert_json(json!({ "affected": 2 }));
    assert_eq!(tags_of(&api, a).await, json!(["new", "x"]));
    assert_eq!(api.get("/api/bookmarks?q=%23keep").await.json()["count"], 0);

    for action in ["tag", "untag"] {
        api.post("/api/bookmarks/bulk")
            .json(json!({ "ids": [a], "action": action }))
            .await
            .assert_unprocessable()
            .assert_json_structure(json!({ "errors": { "tags": [] } }));
        api.post("/api/bookmarks/bulk")
            .json(json!({ "ids": [a], "action": action, "tags": [" , "] }))
            .await
            .assert_unprocessable();
    }
}

#[laravel::test]
async fn bulk_acts_on_everything_a_query_matches(app: Application) {
    let api = Api::new(&app).await;
    let a = bookmark(&api, "https://a.test", "Guide one", &["go"]).await;
    bookmark(&api, "https://b.test", "Guide two", &["go"]).await;
    let c = bookmark(&api, "https://c.test", "Other", &[]).await;

    api.post("/api/bookmarks/bulk")
        .json(json!({ "query": { "q": "guide" }, "action": "unread" }))
        .await
        .assert_json(json!({ "affected": 2 }));
    api.post("/api/bookmarks/bulk")
        .json(json!({ "query": { "q": "guide", "unread": "yes" }, "action": "tag", "tags": ["seen"] }))
        .await
        .assert_json(json!({ "affected": 2 }));
    assert_eq!(tags_of(&api, a).await, json!(["go", "seen"]));
    assert_eq!(tags_of(&api, c).await, json!([]));

    api.post("/api/bookmarks/bulk")
        .json(json!({ "query": { "q": "#go" }, "action": "delete" }))
        .await
        .assert_json(json!({ "affected": 2 }));
    assert_eq!(api.get("/api/bookmarks").await.json()["count"], 1);
    assert_eq!(api.get("/api/bookmarks?q=guide").await.json()["count"], 0);
}

#[laravel::test]
async fn a_delete_must_not_match_everything(app: Application) {
    let api = Api::new(&app).await;
    bookmark(&api, "https://a.test", "A", &[]).await;
    bookmark(&api, "https://b.test", "B", &[]).await;

    for q in ["", "   ", "#", "\"\"", "!bogus", "***", "a or !bogus"] {
        api.post("/api/bookmarks/bulk")
            .json(json!({ "query": { "q": q }, "action": "delete" }))
            .await
            .assert_unprocessable()
            .assert_json_structure(json!({ "errors": { "query": [] } }));
    }
    app.assert_database_count("bookmarks", 2).await;

    // The same queries may drive a harmless action, and a real filter may drive a delete.
    api.post("/api/bookmarks/bulk")
        .json(json!({ "query": { "q": "" }, "action": "read" }))
        .await
        .assert_json(json!({ "affected": 2 }));
    api.post("/api/bookmarks/bulk")
        .json(json!({ "query": { "unread": "no" }, "action": "delete" }))
        .await
        .assert_json(json!({ "affected": 2 }));
    app.assert_database_count("bookmarks", 0).await;
}

#[laravel::test]
async fn bulk_requests_are_validated(app: Application) {
    let api = Api::new(&app).await;
    let a = bookmark(&api, "https://a.test", "A", &[]).await;

    api.post("/api/bookmarks/bulk")
        .json(json!({ "ids": [a], "action": "explode" }))
        .await
        .assert_unprocessable();
    api.post("/api/bookmarks/bulk")
        .json(json!({ "ids": [a] }))
        .await
        .assert_unprocessable();
    api.post("/api/bookmarks/bulk")
        .json(json!({ "action": "read" }))
        .await
        .assert_unprocessable()
        .assert_json_structure(json!({ "errors": { "ids": [] } }));
    api.post("/api/bookmarks/bulk")
        .json(json!({ "query": { "q": "(a" }, "action": "read" }))
        .await
        .assert_unprocessable()
        .assert_json_structure(json!({ "errors": { "query": [] } }));
    app.post("/api/bookmarks/bulk")
        .json(json!({ "ids": [a], "action": "delete" }))
        .await
        .assert_unauthorized();

    app.assert_database_count("bookmarks", 1).await;
}
