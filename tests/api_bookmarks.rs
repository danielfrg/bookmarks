use app::models::{Bookmark, Tag};
use app::services::search;
use laravel::model::update;
use laravel::testing::prelude::*;

async fn save(app: &Application, body: serde_json::Value) -> serde_json::Value {
    app.post("/api/bookmarks?capture=none").json(body).await.json()
}

fn ids(response: &serde_json::Value) -> Vec<i64> {
    response["results"]
        .as_array()
        .unwrap()
        .iter()
        .map(|bookmark| bookmark["id"].as_i64().unwrap())
        .collect()
}

#[laravel::test]
async fn saving_creates_then_merges(app: Application) {
    app.post("/api/bookmarks?capture=none")
        .json(json!({ "url": "https://example.com/a", "title": "One", "tags": ["Go", "web"] }))
        .await
        .assert_created()
        .assert_json(json!({ "title": "One", "tags": ["go", "web"], "reader_status": "none" }));

    app.post("/api/bookmarks?capture=none")
        .json(json!({ "url": "https://example.com/a", "title": "Two" }))
        .await
        .assert_ok()
        .assert_json(json!({ "title": "Two", "tags": ["go", "web"] }));

    app.assert_database_count("bookmarks", 1).await;
}

#[laravel::test]
async fn a_bookmark_has_the_full_shape(app: Application) {
    let bookmark = save(&app, json!({ "url": "https://example.com/a" })).await;

    let keys: Vec<&str> = bookmark.as_object().unwrap().keys().map(String::as_str).collect();
    assert_eq!(
        keys,
        [
            "id",
            "url",
            "title",
            "description",
            "notes",
            "tags",
            "unread",
            "favicon_url",
            "preview_image_url",
            "web_archive_url",
            "date_added",
            "date_modified",
            "archive_count",
            "basic_capture_only",
            "latest_archive_url",
            "reader_status",
        ]
    );
    assert_eq!(bookmark["url"], "https://example.com/a");
    assert_eq!(bookmark["title"], "");
    assert_eq!(bookmark["tags"], json!([]));
    assert_eq!(bookmark["unread"], false);
    assert_eq!(bookmark["favicon_url"], "");
    assert_eq!(bookmark["preview_image_url"], "");
    assert_eq!(bookmark["web_archive_url"], "");
    assert_eq!(bookmark["archive_count"], 0);
    assert_eq!(bookmark["basic_capture_only"], false);
    assert_eq!(bookmark["latest_archive_url"], "");
    assert_eq!(bookmark["reader_status"], "none");
    assert_eq!(bookmark["date_added"], bookmark["date_modified"]);
    assert!(bookmark["date_added"].as_str().unwrap().ends_with('Z'));
}

#[laravel::test]
async fn file_names_become_urls(app: Application) -> laravel::Result<()> {
    let mut bookmark = Bookmark::factory().create().await?;
    update!(bookmark {
        favicon_file: "f.png",
        preview_file: "p.jpg",
        web_archive_url: "https://web.archive.org/web/2026/https://example.com",
    })
    .await?;

    app.get(format!("/api/bookmarks/{}", bookmark.id))
        .await
        .assert_ok()
        .assert_json(json!({
            "favicon_url": "/favicons/f.png",
            "preview_image_url": "/previews/p.jpg",
            "web_archive_url": "https://web.archive.org/web/2026/https://example.com",
        }));

    Ok(())
}

#[laravel::test]
async fn show_patch_and_delete(app: Application) {
    let bookmark = save(&app, json!({ "url": "https://example.com/a", "title": "T" })).await;
    let path = format!("/api/bookmarks/{}", bookmark["id"]);

    app.get(&path).await.assert_ok().assert_json(json!({ "title": "T" }));

    app.patch(&path)
        .json(json!({ "unread": true, "tags": ["x"] }))
        .await
        .assert_ok()
        .assert_json(json!({ "unread": true, "title": "T", "tags": ["x"] }));

    app.delete(&path).await.assert_no_content();
    app.get(&path).await.assert_not_found();
    app.assert_database_count("bookmarks", 0).await;
}

#[laravel::test]
async fn patch_clears_tags_with_an_empty_list_and_keeps_them_when_absent(app: Application) {
    let bookmark = save(&app, json!({ "url": "https://example.com/a", "tags": ["go", "web"] })).await;
    let path = format!("/api/bookmarks/{}", bookmark["id"]);

    app.patch(&path)
        .json(json!({ "title": "New" }))
        .await
        .assert_json(json!({ "title": "New", "tags": ["go", "web"] }));

    app.patch(&path)
        .json(json!({ "tags": null }))
        .await
        .assert_json(json!({ "tags": ["go", "web"] }));

    app.patch(&path)
        .json(json!({ "tags": [] }))
        .await
        .assert_ok()
        .assert_json_count_at("tags", 0);
}

#[laravel::test]
async fn empty_text_clears_a_field_and_absent_text_keeps_it(app: Application) {
    let bookmark = save(
        &app,
        json!({ "url": "https://example.com/a", "title": "T", "notes": "n", "description": "d" }),
    )
    .await;
    let path = format!("/api/bookmarks/{}", bookmark["id"]);

    app.patch(&path)
        .json(json!({ "title": "", "notes": null, "unread": null }))
        .await
        .assert_ok()
        .assert_json(json!({ "title": "", "notes": "", "description": "d", "unread": false }));
}

#[laravel::test]
async fn tags_in_one_string_are_split(app: Application) {
    app.post("/api/bookmarks")
        .json(json!({ "url": "https://example.com/a", "tags": ["Go, web", " rust\tGO "] }))
        .await
        .assert_created()
        .assert_json(json!({ "tags": ["go", "rust", "web"] }));
}

#[laravel::test]
async fn invalid_urls_are_rejected(app: Application) {
    let too_long = format!("https://x.com/{}", "a".repeat(2049 - "https://x.com/".len()));
    let bad = [
        "ftp://x",
        "not a url",
        "",
        "   ",
        "https://",
        "javascript:alert(1)",
        too_long.as_str(),
    ];

    for url in bad {
        app.post("/api/bookmarks")
            .json(json!({ "url": url }))
            .await
            .assert_unprocessable()
            .assert_json_structure(json!({ "message": [], "errors": { "url": [] } }));
    }
    app.post("/api/bookmarks").json(json!({})).await.assert_unprocessable();

    app.assert_database_count("bookmarks", 0).await;
}

#[laravel::test]
async fn valid_urls_are_accepted_and_trimmed(app: Application) {
    let longest = format!("https://x.com/{}", "a".repeat(2048 - "https://x.com/".len()));

    app.post("/api/bookmarks")
        .json(json!({ "url": "  HTTP://x.com/a?b=1#c  " }))
        .await
        .assert_created()
        .assert_json(json!({ "url": "HTTP://x.com/a?b=1#c" }));
    app.post("/api/bookmarks")
        .json(json!({ "url": longest }))
        .await
        .assert_created();
}

#[laravel::test]
async fn patching_the_url(app: Application) {
    let a = save(&app, json!({ "url": "https://example.com/a" })).await;
    let b = save(&app, json!({ "url": "https://example.com/b" })).await;

    app.patch(format!("/api/bookmarks/{}", b["id"]))
        .json(json!({ "url": "https://Example.com/a/" }))
        .await
        .assert_status(409)
        .assert_json(json!({ "message": "A bookmark with this URL already exists." }));

    app.patch(format!("/api/bookmarks/{}", b["id"]))
        .json(json!({ "url": "nope" }))
        .await
        .assert_unprocessable();

    app.patch(format!("/api/bookmarks/{}", a["id"]))
        .json(json!({ "url": "", "title": "kept url" }))
        .await
        .assert_ok()
        .assert_json(json!({ "url": "https://example.com/a", "title": "kept url" }));

    app.patch(format!("/api/bookmarks/{}", a["id"]))
        .json(json!({ "url": "https://example.com/c" }))
        .await
        .assert_ok()
        .assert_json(json!({ "url": "https://example.com/c" }));
}

#[laravel::test]
async fn missing_bookmarks_are_not_found(app: Application) {
    for path in ["/api/bookmarks/9999", "/api/bookmarks/abc"] {
        app.get(path).await.assert_not_found();
        app.patch(path).json(json!({ "title": "x" })).await.assert_not_found();
        app.delete(path).await.assert_not_found();
    }
}

#[laravel::test]
async fn unknown_fields_are_ignored(app: Application) {
    let bookmark = app
        .post("/api/bookmarks?capture=none")
        .json(json!({ "url": "https://example.com/x", "future_field": 1 }))
        .await
        .assert_created()
        .json();

    app.patch(format!("/api/bookmarks/{}", bookmark["id"]))
        .json(json!({ "title": "n", "future_field": [1] }))
        .await
        .assert_ok();
}

#[laravel::test]
async fn invalid_save_options_fall_back_to_the_default(app: Application) {
    app.post("/api/bookmarks?capture=bogus")
        .json(json!({ "url": "https://example.com/z" }))
        .await
        .assert_created();
}

#[laravel::test]
async fn the_list_is_paged_and_counted(app: Application) -> laravel::Result<()> {
    Bookmark::factory().count(2).create().await?;

    let page = app.get("/api/bookmarks?limit=1").await.assert_ok().json();
    assert_eq!(page["count"], 2);
    assert_eq!(page["results"].as_array().unwrap().len(), 1);
    assert_eq!(page["results"][0]["snippet"], "");
    assert_eq!(page["results"][0]["tags"], json!([]));

    app.get("/api/bookmarks?limit=0")
        .await
        .assert_json_count_at("results", 2);
    app.get("/api/bookmarks?limit=9999")
        .await
        .assert_json_count_at("results", 2);
    app.get("/api/bookmarks?limit=-1")
        .await
        .assert_json_count_at("results", 2);
    app.get("/api/bookmarks?offset=1")
        .await
        .assert_json_count_at("results", 1);

    let beyond = app.get("/api/bookmarks?offset=5").await.assert_ok().json();
    assert_eq!(beyond["count"], 2);
    assert_eq!(beyond["results"], json!([]));

    Ok(())
}

#[laravel::test]
async fn the_list_is_capped_at_500(app: Application) -> laravel::Result<()> {
    Bookmark::factory().count(501).create().await?;

    app.get("/api/bookmarks?limit=9999")
        .await
        .assert_json_count_at("results", 500);
    app.get("/api/bookmarks").await.assert_json_count_at("results", 50);

    Ok(())
}

#[laravel::test]
async fn the_list_includes_each_bookmarks_tags(app: Application) -> laravel::Result<()> {
    let tags = Tag::factory().count(2).create().await?;
    Bookmark::factory().has(Bookmark::tags, &tags).create().await?;

    let mut names: Vec<&str> = tags.iter().map(|tag| tag.name.as_str()).collect();
    names.sort_unstable();

    app.get("/api/bookmarks")
        .await
        .assert_ok()
        .assert_json(json!({ "results": [{ "tags": names }] }));

    Ok(())
}

#[laravel::test]
async fn the_list_filters_by_unread(app: Application) -> laravel::Result<()> {
    let read = Bookmark::factory().create().await?;
    let unread = Bookmark::factory().unread().create().await?;

    assert_eq!(ids(&app.get("/api/bookmarks?unread=yes").await.json()), [unread.id]);
    assert_eq!(ids(&app.get("/api/bookmarks?unread=no").await.json()), [read.id]);
    assert_eq!(app.get("/api/bookmarks?unread=yes").await.json()["count"], 1);
    assert_eq!(
        app.get("/api/bookmarks?unread=maybe").await.assert_ok().json()["count"],
        2
    );

    Ok(())
}

#[laravel::test]
async fn the_list_sorts(app: Application) -> laravel::Result<()> {
    let first = Bookmark::factory()
        .state(|bookmark, _| bookmark.title("banana"))
        .create()
        .await?;
    app.travel(1.hour());
    let second = Bookmark::factory()
        .state(|bookmark, _| bookmark.title("Apple"))
        .create()
        .await?;
    app.travel(1.hour());
    let third = Bookmark::factory()
        .state(|bookmark, _| bookmark.title("cherry"))
        .create()
        .await?;
    app.travel(1.hour());
    app.patch(format!("/api/bookmarks/{}", first.id))
        .json(json!({ "notes": "touched" }))
        .await
        .assert_ok();

    let (a, b, c) = (first.id, second.id, third.id);
    let cases = [
        ("", [c, b, a]),
        ("?sort=added_desc", [c, b, a]),
        ("?sort=added_asc", [a, b, c]),
        ("?sort=modified_desc", [a, c, b]),
        ("?sort=modified_asc", [b, c, a]),
        ("?sort=title_asc", [b, a, c]),
        ("?sort=title_desc", [c, a, b]),
        ("?sort=nope", [c, b, a]),
    ];
    for (query, expected) in cases {
        let response = app.get(format!("/api/bookmarks{query}")).await.assert_ok().json();
        assert_eq!(ids(&response), expected, "{query}");
    }

    Ok(())
}

#[laravel::test]
async fn the_list_breaks_ties_by_id(app: Application) -> laravel::Result<()> {
    let bookmarks = Bookmark::factory()
        .count(3)
        .state(|bookmark, _| bookmark.title("same"))
        .create()
        .await?;
    let (a, b, c) = (bookmarks[0].id, bookmarks[1].id, bookmarks[2].id);

    assert_eq!(ids(&app.get("/api/bookmarks").await.json()), [c, b, a]);
    assert_eq!(ids(&app.get("/api/bookmarks?sort=added_asc").await.json()), [a, b, c]);
    assert_eq!(ids(&app.get("/api/bookmarks?sort=title_asc").await.json()), [a, b, c]);
    assert_eq!(ids(&app.get("/api/bookmarks?sort=title_desc").await.json()), [c, b, a]);

    Ok(())
}

#[laravel::test]
async fn check_reports_an_existing_bookmark(app: Application) {
    app.get("/api/bookmarks/check?url=https://example.com/Page/?b=2%26a=1")
        .await
        .assert_ok()
        .assert_json(json!({
            "bookmark": null,
            "basic_capture_only": false,
            "metadata": { "title": "", "description": "", "preview_image_url": "" },
            "auto_tags": [],
        }));

    let bookmark = save(&app, json!({ "url": "https://example.com/Page/?b=2&a=1" })).await;

    app.get("/api/bookmarks/check?url=https://EXAMPLE.com/Page?a=1%26b=2")
        .await
        .assert_ok()
        .assert_json(json!({ "bookmark": { "id": bookmark["id"], "tags": [] }, "auto_tags": [] }));

    app.get("/api/bookmarks/check?url=nope")
        .await
        .assert_bad_request()
        .assert_json_structure(json!({ "message": [], "errors": { "url": [] } }));
    app.get("/api/bookmarks/check").await.assert_bad_request();
}

#[laravel::test]
async fn the_list_searches(app: Application) {
    save(
        &app,
        json!({ "url": "https://example.com/a", "title": "Alpha guide", "tags": ["go"] }),
    )
    .await;
    let b = save(
        &app,
        json!({ "url": "https://example.com/b", "title": "Bravo", "notes": "all about adrenaline here" }),
    )
    .await;

    let found = app.get("/api/bookmarks?q=adrenaline").await.assert_ok().json();
    assert_eq!(found["count"], 1);
    assert_eq!(found["results"][0]["id"], b["id"]);
    assert!(
        found["results"][0]["snippet"]
            .as_str()
            .unwrap()
            .contains("**adrenaline**")
    );

    assert_eq!(app.get("/api/bookmarks?q=%23go").await.json()["count"], 1);
    assert_eq!(app.get("/api/bookmarks?q=alpha%20or%20bravo").await.json()["count"], 2);
    assert_eq!(
        app.get("/api/bookmarks?q=not%20%23go&unread=no").await.json()["count"],
        1
    );
    assert_eq!(app.get("/api/bookmarks?q=zzz").await.json()["count"], 0);
    assert_eq!(app.get("/api/bookmarks?q=%23").await.json()["count"], 2);
    assert_eq!(app.get("/api/bookmarks").await.json()["results"][0]["snippet"], "");
}

#[laravel::test]
async fn the_list_sorts_by_relevance(app: Application) {
    let title = save(
        &app,
        json!({ "url": "https://example.com/a", "title": "Kubernetes guide" }),
    )
    .await;
    app.travel(1.minute());
    let notes = save(
        &app,
        json!({ "url": "https://example.com/b", "title": "Misc", "notes": "about kubernetes" }),
    )
    .await;

    let ranked = app
        .get("/api/bookmarks?q=kubernetes&sort=relevance")
        .await
        .assert_ok()
        .json();
    assert_eq!(
        ids(&ranked),
        [title["id"].as_i64().unwrap(), notes["id"].as_i64().unwrap()]
    );

    let newest = app.get("/api/bookmarks?q=kubernetes").await.json();
    assert_eq!(
        ids(&newest),
        [notes["id"].as_i64().unwrap(), title["id"].as_i64().unwrap()]
    );
}

#[laravel::test]
async fn a_malformed_search_is_rejected(app: Application) {
    app.get("/api/bookmarks?q=(a")
        .await
        .assert_unprocessable()
        .assert_json(json!({
            "errors": { "q": ["The search is not valid: expected ')' but found end of query at position 2."] }
        }));

    let too_long = "a".repeat(1025);
    app.get(format!("/api/bookmarks?q={too_long}"))
        .await
        .assert_unprocessable()
        .assert_json_structure(json!({ "errors": { "q": [] } }));
    app.get(format!("/api/bookmarks?q={}", "a".repeat(1024)))
        .await
        .assert_ok();
}

#[laravel::test]
async fn deleting_through_the_api_removes_the_bookmark_from_search(app: Application) -> laravel::Result<()> {
    let bookmark = save(&app, json!({ "url": "https://example.com/a", "title": "Findable" })).await;
    assert_eq!(app.get("/api/bookmarks?q=findable").await.json()["count"], 1);

    app.delete(format!("/api/bookmarks/{}", bookmark["id"]))
        .await
        .assert_no_content();

    assert_eq!(app.get("/api/bookmarks?q=findable").await.json()["count"], 0);
    search::rebuild().await?;
    assert_eq!(app.get("/api/bookmarks?q=findable").await.json()["count"], 0);

    Ok(())
}
