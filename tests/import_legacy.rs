use app::models::{Bookmark, Settings};
use app::testing::TEST_DATA_DIR;
use laravel::testing::prelude::*;
use rusqlite::Connection;

mod common;
use common::Api;

/// A database in the shape the old app left behind.
fn legacy(name: &str) -> String {
    std::fs::create_dir_all(TEST_DATA_DIR).unwrap();
    let path = format!("{TEST_DATA_DIR}/{name}.db");
    let _ = std::fs::remove_file(&path);

    let old = Connection::open(&path).unwrap();
    old.execute_batch(
        r#"
        CREATE TABLE bookmarks (id INTEGER PRIMARY KEY, url TEXT, url_normalized TEXT, title TEXT, description TEXT,
            notes TEXT, unread INTEGER, favicon_file TEXT, preview_file TEXT, web_archive_url TEXT, date_added TEXT,
            date_modified TEXT);
        CREATE TABLE tags (id INTEGER PRIMARY KEY, name TEXT);
        CREATE TABLE bookmark_tags (bookmark_id INTEGER, tag_id INTEGER);
        CREATE TABLE archives (id INTEGER PRIMARY KEY, bookmark_id INTEGER, source TEXT, content_type TEXT,
            file_name TEXT, display_name TEXT, file_size INTEGER, created_at TEXT);
        CREATE TABLE reader_texts (bookmark_id INTEGER PRIMARY KEY, archive_id INTEGER, status TEXT, title TEXT,
            markdown TEXT, error TEXT, word_count INTEGER, extracted_at TEXT);
        CREATE TABLE saved_searches (id INTEGER PRIMARY KEY, name TEXT, query TEXT, any_tags TEXT, all_tags TEXT,
            excluded_tags TEXT, filter_unread TEXT, sort_order INTEGER, date_created TEXT, date_modified TEXT);
        CREATE TABLE settings (key TEXT PRIMARY KEY, value TEXT);
        CREATE TABLE api_tokens (id INTEGER PRIMARY KEY, name TEXT, token_hash TEXT, prefix TEXT, created_at TEXT,
            last_used_at TEXT);

        INSERT INTO bookmarks VALUES
            (5, 'https://example.com/a', 'https://example.com/a', 'First', 'About it', 'My notes', 1,
                'example.com.png', '', '', '2025-05-24T21:45:35.978134000Z', '2026-11-10T02:53:58.352651914Z'),
            (9, 'https://example.com/b', 'https://example.com/b', 'Second', '', '', 0, '', '', '',
                '2026-11-09T16:11:55.718604000Z', '2026-11-09T16:11:55.718604000Z');
        INSERT INTO tags VALUES (3, 'rust'), (4, 'web');
        INSERT INTO bookmark_tags VALUES (5, 3), (5, 4), (9, 3);
        INSERT INTO archives VALUES (12, 5, 'import', 'text/html', '5/1794273255337240625-import-dcb1a5.gz',
            'Imported snapshot', 1234, '2025-05-24T21:45:35.978134000Z');
        INSERT INTO reader_texts VALUES
            (5, 12, 'ok', 'First', 'The text mentions zebras.', '', 4, '2026-11-10T01:14:15.503862715Z'),
            (9, NULL, 'failed', '', '', 'text could not be extracted', 0, '2026-11-10T01:14:15.503862715Z');
        INSERT INTO saved_searches VALUES (2, 'To read', 'guide', 'rust web', '', 'old', 'yes', 1,
            '2026-11-10T01:14:15.503862715Z', '2026-11-10T01:14:15.503862715Z');
        INSERT INTO settings VALUES ('default_unread', 'true'), ('favicons_enabled', 'false'),
            ('previews_enabled', 'true'), ('wayback_enabled', 'false'),
            ('auto_tag_rules', '"example.com news"'), ('ui', '{"items_per_page":50}');
        INSERT INTO api_tokens VALUES (1, 'Extension',
            'b6d27e0d09b92c549687513a311c480e40a964a435d9d22ccb46edf77dadfd09', 'abcdefgh',
            '2026-11-10T05:02:39.512995003Z', NULL);
        "#,
    )
    .unwrap();

    path
}

#[laravel::test]
async fn the_old_data_is_copied_with_its_ids(app: Application) -> laravel::Result<()> {
    let path = legacy("copied");

    app.command_args(["import:legacy", &path])
        .await
        .assert_successful()
        .assert_error_output_contains(
            "Read 2 bookmarks, 2 tags, 1 archives, 2 reader texts, 1 saved searches and 1 API tokens.",
        );

    let first = Bookmark::detailed(Bookmark::query()).find_or_fail(5).await?;
    assert_eq!(first.title, "First");
    assert!(first.unread);
    assert_eq!(first.favicon_file.as_deref(), Some("example.com.png"));
    assert_eq!(first.preview_file, None);
    assert_eq!(first.created_at.to_string(), "2025-05-24T21:45:35.978134Z");
    assert_eq!(first.archives[0].id, 12);
    assert_eq!(first.archives[0].file_name, "5/1794273255337240625-import-dcb1a5.gz");

    let settings = Settings::current().await?;
    assert!(settings.default_unread);
    assert!(!settings.favicons_enabled);
    assert_eq!(settings.items_per_page, 50);
    assert_eq!(settings.auto_tag_rules, "example.com news");

    let api = Api::new(&app).await;
    api.get("/api/bookmarks/5")
        .await
        .assert_json(json!({ "tags": ["rust", "web"], "reader_status": "ok", "notes": "My notes" }));
    api.get("/api/bookmarks/9")
        .await
        .assert_json(json!({ "tags": ["rust"], "reader_status": "failed" }));
    // The search index is rebuilt, reader text included.
    api.get("/api/bookmarks?q=zebras")
        .await
        .assert_json(json!({ "count": 1 }));
    api.get("/api/bookmarks?q=%23rust")
        .await
        .assert_json(json!({ "count": 2 }));
    api.get("/api/saved-searches").await.assert_json(json!([{
        "id": 2,
        "name": "To read",
        "query": "guide",
        "any_tags": ["rust", "web"],
        "all_tags": [],
        "excluded_tags": ["old"],
        "filter_unread": "yes",
    }]));

    // New rows continue after the imported ids.
    let next = api
        .post("/api/bookmarks?capture=none")
        .json(json!({ "url": "https://example.com/c" }))
        .await
        .json();
    assert_eq!(next["id"], 10);

    Ok(())
}

#[laravel::test]
async fn an_old_token_still_works(app: Application) {
    let path = legacy("tokens");
    app.command_args(["import:legacy", &path]).await.assert_successful();

    // The fixture stores the SHA-256 of this token.
    app.get("/api/tags").token("bk_legacy-token").await.assert_ok();
    app.get("/api/tags").token("bk_another").await.assert_unauthorized();
}

#[laravel::test]
async fn a_database_with_bookmarks_is_left_alone(app: Application) -> laravel::Result<()> {
    let path = legacy("refused");
    Bookmark::factory().create().await?;

    app.command_args(["import:legacy", &path])
        .await
        .assert_failed()
        .assert_error_output_contains("already has bookmarks");
    app.assert_database_count("bookmarks", 1).await;

    Ok(())
}

#[laravel::test]
async fn a_file_that_is_not_the_old_database_imports_nothing(app: Application) {
    app.command_args(["import:legacy", "target/test-data/missing.db"])
        .await
        .assert_failed();
    app.assert_database_count("bookmarks", 0).await;
}
