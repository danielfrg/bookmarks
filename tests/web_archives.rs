use app::actions::archives::{self, NewArchive};
use app::models::{Bookmark, Source};
use laravel::http::client::Attachment;
use laravel::testing::prelude::*;

async fn archive(bookmark: &Bookmark, source: Source) -> laravel::Result<app::models::Archive> {
    archives::add(
        bookmark,
        NewArchive {
            source,
            content_type: "text/html".into(),
            display_name: "page.html".into(),
            contents: b"<html><body>Saved</body></html>".to_vec(),
        },
    )
    .await
}

#[laravel::test]
async fn the_details_dialog_lists_archives_newest_first(app: Application) -> laravel::Result<()> {
    let bookmark = Bookmark::factory().create().await?;
    let older = archive(&bookmark, Source::Server).await?;
    app.travel(1.minute());
    let newer = archive(&bookmark, Source::Extension).await?;

    app.get(format!("/?view={}", bookmark.id))
        .await
        .assert_inertia()
        .has_count("viewing.archives", 2)
        .equals("viewing.archives.0.id", newer.id)
        .equals("viewing.archives.0.source", "extension")
        .equals(
            "viewing.archives.0.view_url",
            format!("/archives/{}", newer.id).as_str(),
        )
        .equals("viewing.archives.1.id", older.id)
        .missing("viewing.archives.0.file_name")
        .equals("viewing.bookmark.archive_count", 2)
        .equals(
            "viewing.bookmark.latest_archive_url",
            format!("/archives/{}", newer.id).as_str(),
        )
        .equals("bookmarks.0.archive_count", 2);
    app.get("/?view=999")
        .await
        .assert_inertia()
        .has_count("viewing.archives", 0);

    Ok(())
}

#[laravel::test]
async fn uploading_from_the_dialog_keeps_it_open(app: Application) -> laravel::Result<()> {
    let bookmark = Bookmark::factory().create().await?;

    app.post(format!("/bookmarks/{0}/archives?view={0}", bookmark.id))
        .from(&format!("/?view={}", bookmark.id))
        .attach(
            "file",
            Attachment::from_data(b"%PDF-1.4".to_vec(), "paper.pdf").mime("application/pdf"),
        )
        .await
        .assert_redirect_to(format!("/?view={}", bookmark.id));

    app.assert_database_has(
        "archives",
        json!({ "bookmark_id": bookmark.id, "source": "upload", "content_type": "application/pdf", "display_name": "paper.pdf" }),
    )
    .await;

    Ok(())
}

#[laravel::test]
async fn deleting_from_the_dialog_keeps_it_open(app: Application) -> laravel::Result<()> {
    let bookmark = Bookmark::factory().create().await?;
    let archive = archive(&bookmark, Source::Upload).await?;

    app.delete(format!("/archives/{}?view={}", archive.id, bookmark.id))
        .from(&format!("/?view={}", bookmark.id))
        .await
        .assert_redirect_to(format!("/?view={}", bookmark.id));

    app.assert_database_count("archives", 0).await;
    app.get(format!("/archives/{}", archive.id)).await.assert_not_found();

    Ok(())
}
