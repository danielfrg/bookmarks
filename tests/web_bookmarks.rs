use app::models::Bookmark;
use laravel::model::update;
use laravel::testing::prelude::*;

#[laravel::test]
async fn adding_a_bookmark_redirects_to_its_details(app: Application) -> laravel::Result<()> {
    let response = app
        .post("/bookmarks?sort=title_asc&new=1&url=https://example.com/a")
        .from("/?sort=title_asc&new=1")
        .json(json!({ "url": "https://example.com/a", "title": "One", "tags": ["Go", "web"], "unread": true }))
        .await;

    let bookmark = Bookmark::query().with(Bookmark::tags).first_or_fail().await?;
    response.assert_redirect_to(format!("/?sort=title_asc&view={}", bookmark.id));
    assert_eq!(bookmark.title, "One");
    assert!(bookmark.unread);
    assert_eq!(bookmark.tags.len(), 2);

    Ok(())
}

#[laravel::test]
async fn adding_an_existing_url_merges(app: Application) -> laravel::Result<()> {
    let existing = Bookmark::factory()
        .state(|bookmark, _| {
            bookmark
                .url("https://example.com/a")
                .url_normalized("https://example.com/a")
                .title("Old")
                .notes("kept")
        })
        .create()
        .await?;

    app.post("/bookmarks")
        .from("/?new=1")
        .form(json!({ "url": "https://EXAMPLE.com/a/", "title": "New" }))
        .await
        .assert_redirect_to(format!("/?view={}", existing.id));

    app.assert_database_count("bookmarks", 1).await;
    app.assert_database_has(
        "bookmarks",
        json!({ "id": existing.id, "title": "New", "notes": "kept" }),
    )
    .await;

    Ok(())
}

#[laravel::test]
async fn invalid_input_redirects_back_with_errors(app: Application) {
    app.post("/bookmarks")
        .from("/?new=1")
        .form(json!({ "url": "ftp://x", "title": "typed" }))
        .await
        .assert_redirect_back_with_errors(&["url"])
        .assert_session_has_input("title", "typed");

    app.assert_database_count("bookmarks", 0).await;
}

#[laravel::test]
async fn editing_updates_and_redirects_where_asked(app: Application) -> laravel::Result<()> {
    let bookmark = Bookmark::factory().create().await?;

    app.patch(format!("/bookmarks/{0}?page=1&view={0}", bookmark.id))
        .from(&format!("/?edit={}", bookmark.id))
        .json(json!({ "title": "Edited", "tags": ["x y"] }))
        .await
        .assert_redirect_to(format!("/?view={}", bookmark.id));

    let bookmark = Bookmark::query().with(Bookmark::tags).find_or_fail(bookmark.id).await?;
    assert_eq!(bookmark.title, "Edited");
    assert_eq!(bookmark.tags.len(), 2);

    Ok(())
}

#[laravel::test]
async fn editing_to_another_bookmarks_url_is_a_field_error(app: Application) -> laravel::Result<()> {
    let taken = Bookmark::factory().create().await?;
    let bookmark = Bookmark::factory().create().await?;

    app.patch(format!("/bookmarks/{}", bookmark.id))
        .from(&format!("/?edit={}", bookmark.id))
        .form(json!({ "url": taken.url }))
        .await
        .assert_redirect_back_with_errors(&["url"]);

    app.assert_database_has("bookmarks", json!({ "id": bookmark.id, "url": bookmark.url }))
        .await;

    Ok(())
}

#[laravel::test]
async fn marking_read_changes_only_unread(app: Application) -> laravel::Result<()> {
    let mut bookmark = Bookmark::factory().unread().create().await?;
    update!(bookmark { notes: "n" }).await?;

    app.patch(format!("/bookmarks/{}?filter=unread", bookmark.id))
        .from("/?filter=unread")
        .form(json!({ "unread": false }))
        .await
        .assert_redirect_to("/?filter=unread");

    app.assert_database_has(
        "bookmarks",
        json!({ "id": bookmark.id, "unread": false, "notes": "n", "title": bookmark.title }),
    )
    .await;

    Ok(())
}

#[laravel::test]
async fn deleting_redirects_to_the_list_and_removes_the_bookmark(app: Application) -> laravel::Result<()> {
    let bookmark = Bookmark::factory().create().await?;

    app.delete(format!("/bookmarks/{}?sort=added_asc", bookmark.id))
        .from(&format!("/?sort=added_asc&view={}", bookmark.id))
        .await
        .assert_redirect_to("/?sort=added_asc");

    app.assert_database_count("bookmarks", 0).await;

    Ok(())
}

#[laravel::test]
async fn deleting_the_last_row_of_the_last_page_lands_on_the_new_last_page(app: Application) -> laravel::Result<()> {
    let bookmarks = Bookmark::factory().count(31).create().await?;
    let oldest = &bookmarks[0];

    app.delete(format!("/bookmarks/{}?page=2", oldest.id))
        .from("/?page=2")
        .follow_redirects()
        .await
        .assert_ok()
        .assert_inertia()
        .equals("filters.page", 1)
        .equals("total", 30)
        .has_count("bookmarks", 30);

    Ok(())
}

#[laravel::test]
async fn changes_to_a_missing_bookmark_are_not_found(app: Application) {
    app.patch("/bookmarks/999")
        .form(json!({ "unread": false }))
        .await
        .assert_not_found();
    app.delete("/bookmarks/999").await.assert_not_found();
}
