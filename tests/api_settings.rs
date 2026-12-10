use app::jobs::SaveToWayback;
use laravel::http::client;
use laravel::queue;
use laravel::testing::prelude::*;

mod common;
use common::Api;

#[laravel::test]
async fn settings_start_with_the_defaults(app: Application) {
    let api = Api::new(&app).await;

    api.get("/api/settings").await.assert_ok().assert_exact_json(json!({
        "default_unread": false,
        "items_per_page": 30,
        "favicons_enabled": true,
        "previews_enabled": true,
        "wayback_enabled": false,
        "auto_tag_rules": "",
    }));
}

#[laravel::test]
async fn only_the_settings_that_are_sent_change(app: Application) {
    let api = Api::new(&app).await;

    api.patch("/api/settings")
        .json(json!({ "default_unread": true, "auto_tag_rules": "example.com news" }))
        .await
        .assert_ok()
        .assert_json(json!({ "default_unread": true, "favicons_enabled": true, "auto_tag_rules": "example.com news" }));

    api.patch("/api/settings")
        .json(json!({ "favicons_enabled": false, "items_per_page": 50 }))
        .await
        .assert_ok();

    api.get("/api/settings").await.assert_json(json!({
        "default_unread": true,
        "items_per_page": 50,
        "favicons_enabled": false,
        "auto_tag_rules": "example.com news",
    }));
    app.assert_database_count("settings", 1).await;
}

#[laravel::test]
async fn the_rules_can_be_cleared(app: Application) {
    let api = Api::new(&app).await;
    api.patch("/api/settings")
        .json(json!({ "auto_tag_rules": "example.com news" }))
        .await;

    api.patch("/api/settings")
        .json(json!({ "auto_tag_rules": "" }))
        .await
        .assert_json(json!({ "auto_tag_rules": "" }));
}

#[laravel::test]
async fn items_per_page_stays_between_ten_and_a_hundred(app: Application) {
    let api = Api::new(&app).await;

    for value in [9, 101] {
        api.patch("/api/settings")
            .json(json!({ "items_per_page": value }))
            .await
            .assert_unprocessable()
            .assert_invalid(&["items_per_page"]);
    }

    api.get("/api/settings")
        .await
        .assert_json(json!({ "items_per_page": 30 }));
}

#[laravel::test]
async fn a_new_bookmark_is_unread_by_default_when_the_setting_is_on(app: Application) {
    let api = Api::new(&app).await;
    api.patch("/api/settings").json(json!({ "default_unread": true })).await;

    api.post("/api/bookmarks?capture=none")
        .json(json!({ "url": "https://example.com/a" }))
        .await
        .assert_json(json!({ "unread": true }));
    api.post("/api/bookmarks?capture=none")
        .json(json!({ "url": "https://example.com/b", "unread": false }))
        .await
        .assert_json(json!({ "unread": false }));

    // Saving it again is not adding it...
    api.patch("/api/settings")
        .json(json!({ "default_unread": false }))
        .await;
    api.post("/api/bookmarks?capture=none")
        .json(json!({ "url": "https://example.com/a", "title": "Again" }))
        .await
        .assert_json(json!({ "unread": true }));
}

#[laravel::test]
async fn a_new_bookmark_gets_the_tags_of_matching_rules(app: Application) {
    let api = Api::new(&app).await;
    api.patch("/api/settings")
        .json(json!({ "auto_tag_rules": "example.com News\nexample.com/video video\nexample.net other" }))
        .await;

    api.post("/api/bookmarks?capture=none")
        .json(json!({ "url": "https://www.example.com/video/1", "tags": ["mine"] }))
        .await
        .assert_json(json!({ "tags": ["mine", "news", "video"] }));
    api.get("/api/bookmarks?q=%23video")
        .await
        .assert_json(json!({ "count": 1 }));

    // Only when it is added: tags removed later stay removed.
    api.post("/api/bookmarks?capture=none")
        .json(json!({ "url": "https://www.example.com/video/1", "tags": ["mine"] }))
        .await
        .assert_json(json!({ "tags": ["mine"] }));
}

#[laravel::test]
async fn the_check_says_which_tags_would_be_added(app: Application) {
    let _http = client::fake().with("example.com/*", "<title>Page</title>");
    let api = Api::new(&app).await;
    api.patch("/api/settings")
        .json(json!({ "auto_tag_rules": "example.com news reading" }))
        .await;

    api.get("/api/bookmarks/check?url=https://example.com/a")
        .await
        .assert_ok()
        .assert_json(json!({ "auto_tags": ["news", "reading"] }));
}

#[laravel::test]
async fn a_new_bookmark_is_sent_to_the_wayback_machine_when_the_setting_is_on(app: Application) {
    let api = Api::new(&app).await;
    let queue = queue::fake();

    api.post("/api/bookmarks?capture=none")
        .json(json!({ "url": "https://example.com/a" }))
        .await;
    queue.assert_not_pushed::<SaveToWayback>();

    api.patch("/api/settings")
        .json(json!({ "wayback_enabled": true }))
        .await;
    let id = api
        .post("/api/bookmarks?capture=none")
        .json(json!({ "url": "https://example.com/b" }))
        .await
        .json()["id"]
        .as_i64()
        .unwrap();
    queue.assert_pushed_where::<SaveToWayback>(|job| job.bookmark_id == id);

    api.post("/api/bookmarks?capture=none")
        .json(json!({ "url": "https://example.com/b", "title": "Again" }))
        .await;
    queue.assert_pushed_times::<SaveToWayback>(1);
}
