use app::models::{Bookmark, Tag};
use laravel::model::create;
use laravel::testing::prelude::*;

#[laravel::test]
async fn renaming_redirects_to_the_tags_page(app: Application) -> laravel::Result<()> {
    let tag = create!(Tag { name: "old" }).await?;

    app.patch(format!("/tags/{}", tag.id))
        .from("/tags")
        .form(json!({ "name": "New" }))
        .await
        .assert_redirect_to("/tags");

    app.assert_database_has("tags", json!({ "id": tag.id, "name": "new" }))
        .await;

    Ok(())
}

#[laravel::test]
async fn renaming_merges(app: Application) -> laravel::Result<()> {
    let old = create!(Tag { name: "old" }).await?;
    let new = create!(Tag { name: "new" }).await?;
    Bookmark::factory()
        .has(Bookmark::tags, vec![&old, &new])
        .create()
        .await?;
    Bookmark::factory().has(Bookmark::tags, &old).create().await?;

    app.patch(format!("/tags/{}", old.id))
        .from("/tags")
        .form(json!({ "name": "new" }))
        .await
        .assert_redirect_to("/tags");

    app.assert_database_count("tags", 1).await;
    app.assert_database_count("bookmark_tag", 2).await;
    app.get("/tags")
        .await
        .assert_inertia()
        .equals("tags", json!([{ "id": new.id, "name": "new", "count": 2 }]));

    Ok(())
}

#[laravel::test]
async fn an_invalid_name_is_a_field_error(app: Application) -> laravel::Result<()> {
    let tag = create!(Tag { name: "old" }).await?;

    for name in ["", "a b"] {
        app.patch(format!("/tags/{}", tag.id))
            .from("/tags")
            .form(json!({ "name": name }))
            .await
            .assert_redirect_back_with_errors(&["name"]);
    }

    Ok(())
}

#[laravel::test]
async fn deleting_redirects_to_the_tags_page(app: Application) -> laravel::Result<()> {
    let tag = create!(Tag { name: "gone" }).await?;

    app.delete(format!("/tags/{}", tag.id))
        .from("/tags")
        .await
        .assert_redirect_to("/tags");

    app.assert_database_count("tags", 0).await;

    Ok(())
}
