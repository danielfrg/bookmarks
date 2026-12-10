use laravel::testing::prelude::*;

mod common;
use common::Api;

async fn bookmark(api: &Api<'_>, url: &str, title: &str, tags: &[&str], unread: bool) -> i64 {
    api.post("/api/bookmarks?capture=none")
        .json(json!({ "url": url, "title": title, "tags": tags, "unread": unread }))
        .await
        .json()["id"]
        .as_i64()
        .unwrap()
}

fn ids(response: &serde_json::Value) -> Vec<i64> {
    let mut ids: Vec<i64> = response["results"]
        .as_array()
        .unwrap()
        .iter()
        .map(|bookmark| bookmark["id"].as_i64().unwrap())
        .collect();
    ids.sort_unstable();
    ids
}

#[laravel::test]
async fn saved_searches_are_created_listed_and_shown(app: Application) {
    let api = Api::new(&app).await;

    let created = api
        .post("/api/saved-searches")
        .json(json!({
            "name": "Reading",
            "query": "guide",
            "any_tags": ["Go, rust"],
            "all_tags": ["Web"],
            "excluded_tags": ["old"],
            "filter_unread": "yes",
        }))
        .await
        .assert_created()
        .json();

    let keys: Vec<&str> = created.as_object().unwrap().keys().map(String::as_str).collect();
    assert_eq!(
        keys,
        [
            "id",
            "name",
            "query",
            "any_tags",
            "all_tags",
            "excluded_tags",
            "filter_unread",
            "order",
            "date_created",
            "date_modified"
        ]
    );
    assert_eq!(created["name"], "Reading");
    assert_eq!(created["query"], "guide");
    assert_eq!(created["any_tags"], json!(["go", "rust"]));
    assert_eq!(created["all_tags"], json!(["web"]));
    assert_eq!(created["excluded_tags"], json!(["old"]));
    assert_eq!(created["filter_unread"], "yes");
    assert_eq!(created["order"], 1);

    let second = api
        .post("/api/saved-searches")
        .json(json!({ "name": "Bare" }))
        .await
        .assert_created()
        .json();
    assert_eq!(second["order"], 2);
    assert_eq!(second["query"], "");
    assert_eq!(second["any_tags"], json!([]));
    assert_eq!(second["filter_unread"], "off");

    api.get("/api/saved-searches")
        .await
        .assert_ok()
        .assert_json(json!([{ "name": "Reading" }, { "name": "Bare" }]))
        .assert_json_count(2);
    api.get(format!("/api/saved-searches/{}", created["id"]))
        .await
        .assert_ok()
        .assert_json(json!({ "name": "Reading" }));
    api.get("/api/saved-searches/999").await.assert_not_found();
}

#[laravel::test]
async fn saved_searches_are_validated(app: Application) {
    let api = Api::new(&app).await;

    for (body, field) in [
        (json!({ "name": "" }), "name"),
        (json!({ "name": "   " }), "name"),
        (json!({}), "name"),
        (json!({ "name": "x", "query": "(a" }), "query"),
        (json!({ "name": "x", "filter_unread": "maybe" }), "filter_unread"),
    ] {
        api.post("/api/saved-searches")
            .json(body)
            .await
            .assert_unprocessable()
            .assert_json_structure(json!({ "errors": { field: [] } }));
    }

    app.assert_database_count("saved_searches", 0).await;
}

#[laravel::test]
async fn updating_replaces_the_fields_and_keeps_the_order(app: Application) {
    let api = Api::new(&app).await;
    api.post("/api/saved-searches")
        .json(json!({ "name": "First" }))
        .await
        .assert_created();
    let second = api
        .post("/api/saved-searches")
        .json(json!({ "name": "Second", "query": "old", "all_tags": ["a"], "filter_unread": "no" }))
        .await
        .json();
    let path = format!("/api/saved-searches/{}", second["id"]);

    api.put(&path)
        .json(json!({ "name": "Renamed", "any_tags": ["b"] }))
        .await
        .assert_ok()
        .assert_json(json!({
            "id": second["id"],
            "name": "Renamed",
            "query": "",
            "any_tags": ["b"],
            "all_tags": [],
            "filter_unread": "off",
            "order": 2,
        }));
    api.put(&path).json(json!({ "name": "" })).await.assert_unprocessable();
    api.put("/api/saved-searches/999")
        .json(json!({ "name": "x" }))
        .await
        .assert_not_found();

    api.delete(&path).await.assert_no_content();
    api.get(&path).await.assert_not_found();
    api.delete(&path).await.assert_not_found();
}

#[laravel::test]
async fn saved_searches_are_reordered(app: Application) {
    let api = Api::new(&app).await;
    let mut saved = Vec::new();
    for name in ["a", "b", "c"] {
        let created = api
            .post("/api/saved-searches")
            .json(json!({ "name": name }))
            .await
            .json();
        saved.push(created["id"].as_i64().unwrap());
    }

    api.post("/api/saved-searches/reorder")
        .json(json!({ "ids": [saved[2], saved[0], saved[1]] }))
        .await
        .assert_no_content();

    api.get("/api/saved-searches")
        .await
        .assert_json(json!([{ "name": "c", "order": 1 }, { "name": "a", "order": 2 }, { "name": "b", "order": 3 }]));

    api.post("/api/saved-searches/reorder")
        .json(json!({ "ids": [saved[0], 999] }))
        .await
        .assert_not_found();
    api.get("/api/saved-searches")
        .await
        .assert_json(json!([{ "name": "c" }, { "name": "a" }, { "name": "b" }]));
}

#[laravel::test]
async fn the_list_applies_a_saved_search(app: Application) {
    let api = Api::new(&app).await;
    let go_unread = bookmark(&api, "https://1.test", "Go guide", &["go", "web"], true).await;
    let go_read = bookmark(&api, "https://2.test", "Go guide two", &["go", "web"], false).await;
    let rust = bookmark(&api, "https://3.test", "Rust guide", &["rust", "web"], true).await;
    let old = bookmark(&api, "https://4.test", "Old guide", &["go", "web", "old"], true).await;
    bookmark(&api, "https://5.test", "Other", &["go"], true).await;

    let saved = api
        .post("/api/saved-searches")
        .json(json!({
            "name": "Reading",
            "query": "guide",
            "any_tags": ["go", "rust"],
            "all_tags": ["web"],
            "excluded_tags": ["old"],
            "filter_unread": "yes",
        }))
        .await
        .json();
    let path = format!("/api/bookmarks?saved_search={}", saved["id"]);

    let found = api.get(&path).await.assert_ok().json();
    assert_eq!(found["count"], 2);
    assert_eq!(ids(&found), [go_unread, rust]);

    assert_eq!(ids(&api.get(format!("{path}&q=rust")).await.json()), [rust]);
    assert_eq!(ids(&api.get(format!("{path}&unread=no")).await.json()), [] as [i64; 0]);
    api.get("/api/bookmarks?saved_search=999").await.assert_not_found();

    let reads = api
        .post("/api/saved-searches")
        .json(json!({ "name": "Read", "filter_unread": "no" }))
        .await
        .json();
    assert_eq!(
        ids(&api
            .get(format!("/api/bookmarks?saved_search={}", reads["id"]))
            .await
            .json()),
        [go_read]
    );
    let _ = old;
}
