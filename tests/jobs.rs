use std::path::Path;

use app::actions::archives::{self, NewArchive};
use app::actions::bookmarks::{self, Capture, Changes, Saved};
use app::actions::settings;
use app::jobs::{CapturePage, ExtractReaderText, FetchMetadata, SaveToWayback};
use app::models::{Archive, Bookmark, ReaderStatus, ReaderText, Source};
use app::services::search::{self, Search};
use app::testing::TEST_DATA_DIR;
use laravel::http::client;
use laravel::queue;
use laravel::testing::prelude::*;

const HEAD: &str = r#"<html><head><title>Fetched title</title>
<meta name="description" content="Fetched description">
<meta property="og:image" content="https://img.example.net/cover.png"></head><body></body></html>"#;

const SHARED_HEAD: &str =
    r#"<html><head><meta property="og:image" content="https://img.example.net/shared.png"></head></html>"#;

async fn bookmark(url: &str, title: &str) -> laravel::Result<Bookmark> {
    let changes = Changes {
        title: Some(title.to_owned()),
        ..Default::default()
    };
    let (Saved::Created(bookmark) | Saved::Merged(bookmark)) = bookmarks::save(url, changes).await?;

    Ok(bookmark)
}

fn article() -> Vec<u8> {
    std::fs::read(format!("{}/tests/fixtures/article.html", env!("CARGO_MANIFEST_DIR"))).unwrap()
}

async fn html_archive(bookmark: &Bookmark, contents: Vec<u8>) -> laravel::Result<Archive> {
    archives::add(
        bookmark,
        NewArchive {
            source: Source::Extension,
            content_type: "text/html".into(),
            display_name: "page.html".into(),
            contents,
        },
    )
    .await
}

async fn found(query: &str) -> laravel::Result<u64> {
    Search {
        expr: search::parse(query).unwrap(),
        unread: None,
        sort: app::models::Sort::AddedDesc,
        snippets: false,
    }
    .count()
    .await
}

#[laravel::test]
async fn metadata_fills_what_is_empty_and_downloads_the_images(app: Application) -> laravel::Result<()> {
    let _http = client::fake()
        .with("meta.example.com/*", HEAD)
        .with(
            "gstatic.com/*",
            client::response()
                .header("content-type", "image/png")
                .body(vec![0x89, b'P', b'N', b'G']),
        )
        .with(
            "img.example.net/cover.png",
            client::response()
                .header("content-type", "image/png")
                .body(vec![0x89, b'P', b'N', b'G', 1]),
        );
    let saved = bookmark("https://meta.example.com/post", "").await?;
    app.travel(1.hour());

    app.job(FetchMetadata { bookmark_id: saved.id })
        .await
        .assert_succeeded();

    let bookmark = Bookmark::find_or_fail(saved.id).await?;
    assert_eq!(bookmark.title, "Fetched title");
    assert_eq!(bookmark.description, "Fetched description");
    assert_eq!(bookmark.updated_at, saved.updated_at, "a job is not an edit");
    assert_eq!(bookmark.favicon_file.as_deref(), Some("meta.example.com.png"));
    let preview = bookmark.preview_file.clone().expect("a preview file");
    assert!(preview.ends_with(".png") && preview.len() == 64 + 4, "{preview}");
    assert!(Path::new(TEST_DATA_DIR).join("favicons/meta.example.com.png").exists());
    assert!(Path::new(TEST_DATA_DIR).join("previews").join(&preview).exists());
    assert_eq!(found("fetched").await?, 1);

    app.get("/favicons/meta.example.com.png").await.assert_ok();

    Ok(())
}

#[laravel::test]
async fn metadata_keeps_what_the_user_wrote(app: Application) -> laravel::Result<()> {
    let _http = client::fake().with("keep.example.com/*", HEAD).with("*", 404);
    let saved = bookmark("https://keep.example.com/post", "My title").await?;

    app.job(FetchMetadata { bookmark_id: saved.id })
        .await
        .assert_succeeded();

    let bookmark = Bookmark::find_or_fail(saved.id).await?;
    assert_eq!(bookmark.title, "My title");
    assert_eq!(bookmark.description, "Fetched description");
    assert_eq!(bookmark.favicon_file, None);
    assert_eq!(bookmark.preview_file, None);

    Ok(())
}

#[laravel::test]
async fn metadata_for_an_address_inside_the_network_fails_for_good(app: Application) -> laravel::Result<()> {
    let http = client::fake();
    let saved = bookmark("http://192.168.1.10/admin", "Router").await?;

    app.job(FetchMetadata { bookmark_id: saved.id }).await.assert_failed();

    http.assert_nothing_sent();
    assert_eq!(Bookmark::find_or_fail(saved.id).await?.title, "Router");

    Ok(())
}

#[laravel::test]
async fn jobs_for_a_deleted_bookmark_do_nothing(app: Application) {
    let http = client::fake();

    app.job(FetchMetadata { bookmark_id: 999 }).await.assert_succeeded();
    app.job(CapturePage { bookmark_id: 999 }).await.assert_succeeded();
    app.job(ExtractReaderText { bookmark_id: 999 }).await.assert_succeeded();

    http.assert_nothing_sent();
}

#[laravel::test]
async fn a_capture_becomes_a_server_archive(app: Application) -> laravel::Result<()> {
    let _http = client::fake().with(
        "cap.example.com/*",
        client::response()
            .header("content-type", "text/html")
            .body("<html><head><title>T</title></head><body><p>Captured body</p></body></html>".to_owned()),
    );
    let saved = bookmark("https://cap.example.com/page", "Page").await?;
    let queue = queue::fake();

    app.job(CapturePage { bookmark_id: saved.id }).await.assert_succeeded();

    let archive = Archive::query().first_or_fail().await?;
    assert_eq!(archive.bookmark_id, saved.id);
    assert_eq!(archive.source, Source::Server);
    assert_eq!(archive.content_type, "text/html");
    assert_eq!(archive.display_name, "Basic capture");
    queue.assert_pushed_where::<ExtractReaderText>(|job| job.bookmark_id == saved.id);
    app.get(format!("/archives/{}", archive.id))
        .await
        .assert_ok()
        .assert_see("Captured body");

    let detailed = Bookmark::detailed(Bookmark::query()).find_or_fail(saved.id).await?;
    assert!(detailed.has_only_basic_captures());

    Ok(())
}

#[laravel::test]
async fn a_page_that_is_gone_is_not_captured_again(app: Application) -> laravel::Result<()> {
    let _http = client::fake().with("gone.example.com/*", 404);
    let saved = bookmark("https://gone.example.com/page", "Page").await?;

    app.job(CapturePage { bookmark_id: saved.id }).await.assert_failed();

    app.assert_database_count("archives", 0).await;

    Ok(())
}

#[laravel::test]
async fn reader_text_is_extracted_stored_and_searchable(app: Application) -> laravel::Result<()> {
    let saved = bookmark("https://example.com/post", "Post").await?;
    let archive = html_archive(&saved, article()).await?;
    assert_eq!(found("searchable memory").await?, 0);
    app.travel(1.hour());

    app.job(ExtractReaderText { bookmark_id: saved.id })
        .await
        .assert_succeeded();

    let text = ReaderText::first_where(ReaderText::bookmark_id.eq(saved.id))
        .await?
        .expect("reader text");
    assert_eq!(text.status, ReaderStatus::Ok);
    assert_eq!(text.archive_id, Some(archive.id));
    assert!(text.markdown.contains("## Why readable text matters"));
    assert!(text.word_count > 300);
    assert_eq!(text.error, "");
    let bookmark = Bookmark::find_or_fail(saved.id).await?;
    assert_eq!(bookmark.reader_status, ReaderStatus::Ok);
    assert_eq!(bookmark.updated_at, saved.updated_at);
    assert_eq!(found("\"searchable memory\"").await?, 1);

    // Extracting again replaces the row.
    app.job(ExtractReaderText { bookmark_id: saved.id })
        .await
        .assert_succeeded();
    app.assert_database_count("reader_texts", 1).await;

    Ok(())
}

#[laravel::test]
async fn unreadable_archives_are_recorded_as_failed(app: Application) -> laravel::Result<()> {
    let saved = bookmark("https://example.com/post", "Post").await?;
    html_archive(
        &saved,
        b"<html><body><nav><a href=\"/\">Home</a></nav></body></html>".to_vec(),
    )
    .await?;

    app.job(ExtractReaderText { bookmark_id: saved.id })
        .await
        .assert_succeeded();

    let text = ReaderText::first_where(ReaderText::bookmark_id.eq(saved.id))
        .await?
        .unwrap();
    assert_eq!(text.status, ReaderStatus::Failed);
    assert_eq!(text.error, "no readable content");
    assert_eq!(
        Bookmark::find_or_fail(saved.id).await?.reader_status,
        ReaderStatus::Failed
    );

    Ok(())
}

#[laravel::test]
async fn a_bookmark_with_nothing_readable_has_no_reader_text(app: Application) -> laravel::Result<()> {
    let saved = bookmark("https://example.com/post", "Post").await?;
    archives::add(
        &saved,
        NewArchive {
            source: Source::Upload,
            content_type: "image/png".into(),
            display_name: "shot.png".into(),
            contents: vec![1, 2, 3],
        },
    )
    .await?;

    app.job(ExtractReaderText { bookmark_id: saved.id })
        .await
        .assert_succeeded();

    let text = ReaderText::first_where(ReaderText::bookmark_id.eq(saved.id))
        .await?
        .unwrap();
    assert_eq!(text.status, ReaderStatus::None);
    assert_eq!(text.archive_id, None);

    Ok(())
}

#[laravel::test]
async fn saving_queues_the_background_work(_app: Application) -> laravel::Result<()> {
    let queue = queue::fake();

    let Saved::Created(created) = bookmarks::save("https://example.com/a", Changes::default()).await? else {
        panic!("expected a new bookmark");
    };
    queue.assert_pushed_where::<FetchMetadata>(|job| job.bookmark_id == created.id);
    queue.assert_pushed_where::<CapturePage>(|job| job.bookmark_id == created.id);

    // An existing bookmark without an archive is captured, but its metadata is not fetched again.
    bookmarks::save("https://example.com/a", Changes::default()).await?;
    queue.assert_pushed_times::<FetchMetadata>(1);
    queue.assert_pushed_times::<CapturePage>(2);

    bookmarks::save_with("https://example.com/b", Changes::default(), Capture::None).await?;
    queue.assert_pushed_times::<FetchMetadata>(2);
    queue.assert_pushed_times::<CapturePage>(2);

    Ok(())
}

#[laravel::test]
async fn an_archived_bookmark_is_not_captured_on_save(_app: Application) -> laravel::Result<()> {
    let saved = bookmark("https://example.com/a", "A").await?;
    let queue = queue::fake();

    html_archive(&saved, article()).await?;
    queue.assert_pushed_where::<ExtractReaderText>(|job| job.bookmark_id == saved.id);

    bookmarks::save("https://example.com/a", Changes::default()).await?;
    queue.assert_not_pushed::<CapturePage>();

    Ok(())
}

#[laravel::test]
async fn a_replaced_preview_is_deleted_with_its_last_user(app: Application) -> laravel::Result<()> {
    let _http = client::fake()
        .with("one.example.com/*", SHARED_HEAD)
        .with("two.example.com/*", SHARED_HEAD)
        .with(
            "img.example.net/shared.png",
            client::response()
                .header("content-type", "image/png")
                .body(vec![0x89, b'P', b'N', b'G']),
        )
        .with("*", 404);
    let one = bookmark("https://one.example.com/", "").await?;
    let two = bookmark("https://two.example.com/", "").await?;
    app.job(FetchMetadata { bookmark_id: one.id }).await.assert_succeeded();
    app.job(FetchMetadata { bookmark_id: two.id }).await.assert_succeeded();
    let preview = Bookmark::find_or_fail(one.id).await?.preview_file.expect("a preview");
    let file = Path::new(TEST_DATA_DIR).join("previews").join(&preview);

    bookmarks::delete(Bookmark::find_or_fail(one.id).await?).await?;
    assert!(file.exists(), "still used by the other bookmark");

    bookmarks::delete(Bookmark::find_or_fail(two.id).await?).await?;
    assert!(!file.exists());

    Ok(())
}

#[laravel::test]
async fn metadata_leaves_the_images_that_are_turned_off(app: Application) -> laravel::Result<()> {
    let _http = client::fake().with("quiet.example.com/*", HEAD);
    settings::update(settings::Changes {
        favicons_enabled: Some(false),
        previews_enabled: Some(false),
        ..Default::default()
    })
    .await?;
    let saved = bookmark("https://quiet.example.com/post", "").await?;

    app.job(FetchMetadata { bookmark_id: saved.id })
        .await
        .assert_succeeded();

    let bookmark = Bookmark::find_or_fail(saved.id).await?;
    assert_eq!(bookmark.title, "Fetched title");
    assert_eq!(bookmark.favicon_file, None);
    assert_eq!(bookmark.preview_file, None);

    Ok(())
}

#[laravel::test]
async fn the_wayback_snapshot_is_remembered(app: Application) -> laravel::Result<()> {
    let _http = client::fake().with("web.archive.org/save/*", "saved");
    let saved = bookmark("https://example.com/kept", "Kept").await?;
    app.travel(1.hour());

    app.job(SaveToWayback { bookmark_id: saved.id })
        .await
        .assert_succeeded();

    let bookmark = Bookmark::find_or_fail(saved.id).await?;
    let snapshot = bookmark.web_archive_url.expect("a snapshot URL");
    assert!(snapshot.starts_with("https://web.archive.org/"), "{snapshot}");
    assert!(snapshot.ends_with("https://example.com/kept"), "{snapshot}");
    assert_eq!(bookmark.updated_at, saved.updated_at, "a job is not an edit");

    Ok(())
}

#[laravel::test]
async fn a_wayback_save_that_is_refused_is_tried_again(app: Application) -> laravel::Result<()> {
    let _http = client::fake().with("web.archive.org/save/*", client::response().status(429));
    let saved = bookmark("https://example.com/busy", "Busy").await?;

    app.job(SaveToWayback { bookmark_id: saved.id }).await.assert_failed();

    assert_eq!(Bookmark::find_or_fail(saved.id).await?.web_archive_url, None);

    Ok(())
}
