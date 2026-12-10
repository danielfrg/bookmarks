use app::actions::bookmarks::{self, Changes, Saved};
use app::actions::saved_searches::{self, Attributes};
use app::models::{Bookmark, FilterUnread};
use laravel::testing::prelude::*;

async fn bookmark(url: &str, title: &str, tags: &[&str]) -> laravel::Result<i64> {
    let changes = Changes {
        title: Some(title.to_owned()),
        tags: Some(tags.iter().map(|tag| (*tag).to_owned()).collect()),
        ..Default::default()
    };
    let (Saved::Created(bookmark) | Saved::Merged(bookmark)) = bookmarks::save(url, changes).await?;

    Ok(bookmark.id)
}

#[laravel::test]
async fn selected_bookmarks_are_changed_and_the_list_says_so(app: Application) -> laravel::Result<()> {
    let a = bookmark("https://a.test", "A", &[]).await?;
    let b = bookmark("https://b.test", "B", &[]).await?;
    bookmark("https://c.test", "C", &[]).await?;

    let response = app
        .post("/bookmarks/bulk?sort=title_asc&view=1")
        .from("/?sort=title_asc")
        .json(json!({ "ids": [a, b], "action": "unread" }))
        .follow_redirects()
        .await;
    response
        .assert_ok()
        .assert_inertia()
        .equals("filters.sort", "title_asc")
        .equals("viewing", json!(null))
        .flash("notice", "Updated 2 bookmarks");
    assert_eq!(Bookmark::query().filter(Bookmark::unread.eq(true)).count().await?, 2);

    app.post("/bookmarks/bulk")
        .from("/")
        .json(json!({ "ids": [a], "action": "tag", "tags": ["x y"] }))
        .follow_redirects()
        .await
        .assert_inertia()
        .flash("notice", "Updated 1 bookmark");
    app.get("/?q=%23x").await.assert_inertia().equals("total", 1);

    Ok(())
}

#[laravel::test]
async fn all_matching_uses_the_lists_search(app: Application) -> laravel::Result<()> {
    bookmark("https://a.test", "Guide one", &["go"]).await?;
    bookmark("https://b.test", "Guide two", &["go"]).await?;
    bookmark("https://c.test", "Other", &["go"]).await?;

    app.post("/bookmarks/bulk?q=guide")
        .from("/?q=guide")
        .json(json!({ "all_matching": true, "action": "delete" }))
        .await
        .assert_redirect_to("/?q=guide");

    app.assert_database_count("bookmarks", 1).await;

    Ok(())
}

#[laravel::test]
async fn all_matching_follows_a_saved_search(app: Application) -> laravel::Result<()> {
    bookmark("https://a.test", "A", &["go"]).await?;
    bookmark("https://b.test", "B", &["rust"]).await?;
    let saved = saved_searches::create(Attributes {
        name: "Go".into(),
        search: String::new(),
        any_tags: Vec::new(),
        all_tags: vec!["go".into()],
        excluded_tags: Vec::new(),
        filter_unread: FilterUnread::Off,
    })
    .await?;

    app.post(format!("/bookmarks/bulk?saved={}", saved.id))
        .from("/")
        .json(json!({ "all_matching": true, "action": "delete" }))
        .await
        .assert_redirect_to(format!("/?saved={}", saved.id));

    app.assert_database_count("bookmarks", 1).await;
    app.get("/?q=%23rust").await.assert_inertia().equals("total", 1);

    Ok(())
}

#[laravel::test]
async fn deleting_everything_is_refused(app: Application) -> laravel::Result<()> {
    bookmark("https://a.test", "A", &[]).await?;

    app.post("/bookmarks/bulk")
        .from("/")
        .json(json!({ "all_matching": true, "action": "delete" }))
        .await
        .assert_unprocessable();
    app.post("/bookmarks/bulk?q=a%20and")
        .from("/")
        .json(json!({ "all_matching": true, "action": "read" }))
        .await
        .assert_unprocessable();
    app.post("/bookmarks/bulk")
        .from("/")
        .json(json!({ "ids": [1], "action": "tag" }))
        .await
        .assert_unprocessable();

    app.assert_database_count("bookmarks", 1).await;

    Ok(())
}
