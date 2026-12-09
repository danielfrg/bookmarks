use app::models::{Bookmark, Tag};
use laravel::db;
use laravel::model::create;
use laravel::testing::prelude::*;

#[laravel::test]
async fn a_bookmark_has_tags(app: Application) -> laravel::Result<()> {
    let bookmark = Bookmark::factory().create().await?;
    let tags = Tag::factory().count(2).create().await?;

    bookmark.tags().attach(&tags).await?;

    let bookmark = Bookmark::query().with(Bookmark::tags).find_or_fail(bookmark.id).await?;
    assert_eq!(bookmark.tags.len(), 2);
    app.assert_database_count("bookmark_tag", 2).await;

    Ok(())
}

#[laravel::test]
async fn deleting_a_bookmark_removes_its_tag_links(app: Application) -> laravel::Result<()> {
    let bookmark = Bookmark::factory()
        .has(Bookmark::tags, Tag::factory().count(2))
        .create()
        .await?;

    bookmark.delete().await?;

    app.assert_database_count("bookmark_tag", 0).await;
    app.assert_database_count("tags", 2).await;

    Ok(())
}

#[laravel::test]
async fn deleting_a_tag_removes_its_links(app: Application) -> laravel::Result<()> {
    let tag = Tag::factory().create().await?;
    Bookmark::factory().count(2).has(Bookmark::tags, &tag).create().await?;

    tag.delete().await?;

    app.assert_database_count("bookmark_tag", 0).await;
    app.assert_database_count("bookmarks", 2).await;

    Ok(())
}

#[laravel::test]
async fn normalized_urls_are_unique(_app: Application) -> laravel::Result<()> {
    let first = Bookmark::factory().create().await?;

    let error = create!(Bookmark {
        url: "https://example.com/other",
        url_normalized: &first.url_normalized,
    })
    .await
    .unwrap_err();

    assert!(db::is_unique_violation(&error));

    Ok(())
}

#[laravel::test]
async fn tag_names_are_unique(_app: Application) -> laravel::Result<()> {
    create!(Tag { name: "rust" }).await?;

    let error = create!(Tag { name: "rust" }).await.unwrap_err();

    assert!(db::is_unique_violation(&error));

    Ok(())
}
