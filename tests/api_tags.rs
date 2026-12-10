use app::models::{Bookmark, Tag};
use laravel::model::create;
use laravel::testing::prelude::*;

async fn tag(name: &str) -> laravel::Result<Tag> {
    create!(Tag { name }).await
}

async fn bookmark_tagged(tags: &[&Tag]) -> laravel::Result<Bookmark> {
    Bookmark::factory().has(Bookmark::tags, tags.to_vec()).create().await
}

#[laravel::test]
async fn tags_are_listed_with_counts(app: Application) -> laravel::Result<()> {
    let b = tag("b").await?;
    let a = tag("a").await?;
    let c = tag("c").await?;
    bookmark_tagged(&[&a, &b]).await?;
    bookmark_tagged(&[&b]).await?;

    app.get("/api/tags").await.assert_ok().assert_json(json!([
        { "id": a.id, "name": "a", "count": 1 },
        { "id": b.id, "name": "b", "count": 2 },
        { "id": c.id, "name": "c", "count": 0 },
    ]));

    let tags = app.get("/api/tags").await.json();
    let keys: Vec<&str> = tags[0].as_object().unwrap().keys().map(String::as_str).collect();
    assert_eq!(keys, ["id", "name", "count"]);

    Ok(())
}

#[laravel::test]
async fn no_tags_is_an_empty_list(app: Application) {
    assert_eq!(app.get("/api/tags").await.assert_ok().json(), json!([]));
}

#[laravel::test]
async fn renaming_normalizes_the_name(app: Application) -> laravel::Result<()> {
    let old = tag("old").await?;
    bookmark_tagged(&[&old]).await?;

    app.patch(format!("/api/tags/{}", old.id))
        .json(json!({ "name": " New " }))
        .await
        .assert_ok()
        .assert_json(json!({ "id": old.id, "name": "new", "count": 1 }));

    app.assert_database_has("tags", json!({ "id": old.id, "name": "new" }))
        .await;

    Ok(())
}

#[laravel::test]
async fn renaming_to_the_same_name_changes_nothing(app: Application) -> laravel::Result<()> {
    let rust = tag("rust").await?;

    app.patch(format!("/api/tags/{}", rust.id))
        .json(json!({ "name": "RUST" }))
        .await
        .assert_ok()
        .assert_json(json!({ "id": rust.id, "name": "rust", "count": 0 }));

    Ok(())
}

#[laravel::test]
async fn renaming_rejects_anything_but_one_name(app: Application) -> laravel::Result<()> {
    let old = tag("old").await?;
    let too_long = "a".repeat(65);

    for name in ["", "  ", "a b", "a,b", too_long.as_str()] {
        app.patch(format!("/api/tags/{}", old.id))
            .json(json!({ "name": name }))
            .await
            .assert_unprocessable()
            .assert_json_structure(json!({ "errors": { "name": [] } }));
    }
    app.patch(format!("/api/tags/{}", old.id))
        .json(json!({}))
        .await
        .assert_unprocessable();

    app.assert_database_has("tags", json!({ "id": old.id, "name": "old" }))
        .await;

    Ok(())
}

#[laravel::test]
async fn renaming_to_an_existing_name_merges(app: Application) -> laravel::Result<()> {
    let old = tag("old").await?;
    let new = tag("new").await?;
    let both = bookmark_tagged(&[&old, &new]).await?;
    let only_old = bookmark_tagged(&[&old]).await?;

    app.patch(format!("/api/tags/{}", old.id))
        .json(json!({ "name": "new" }))
        .await
        .assert_ok()
        .assert_json(json!({ "id": new.id, "name": "new", "count": 2 }));

    app.assert_database_count("tags", 1).await;
    app.assert_database_count("bookmark_tag", 2).await;
    for bookmark in [both, only_old] {
        app.get(format!("/api/bookmarks/{}", bookmark.id))
            .await
            .assert_json(json!({ "tags": ["new"] }))
            .assert_json_count_at("tags", 1);
    }

    Ok(())
}

#[laravel::test]
async fn deleting_a_tag_removes_it_from_bookmarks(app: Application) -> laravel::Result<()> {
    let gone = tag("gone").await?;
    let bookmark = bookmark_tagged(&[&gone]).await?;

    app.delete(format!("/api/tags/{}", gone.id)).await.assert_no_content();

    app.assert_database_count("tags", 0).await;
    app.get(format!("/api/bookmarks/{}", bookmark.id))
        .await
        .assert_ok()
        .assert_json_count_at("tags", 0);

    Ok(())
}

#[laravel::test]
async fn missing_tags_are_not_found(app: Application) {
    app.patch("/api/tags/9999")
        .json(json!({ "name": "x" }))
        .await
        .assert_not_found();
    app.delete("/api/tags/9999").await.assert_not_found();
}
