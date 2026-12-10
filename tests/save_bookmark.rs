use app::actions::bookmarks::{self, Changes, Saved, UrlTaken};
use app::models::Bookmark;
use laravel::testing::prelude::*;

fn tags(names: &[&str]) -> Option<Vec<String>> {
    Some(names.iter().map(|name| (*name).to_owned()).collect())
}

fn tag_names(bookmark: &Bookmark) -> Vec<&str> {
    bookmark.tags.iter().map(|tag| tag.name.as_str()).collect()
}

async fn saved(url: &str, changes: Changes) -> laravel::Result<Bookmark> {
    Ok(match bookmarks::save(url, changes).await? {
        Saved::Created(bookmark) | Saved::Merged(bookmark) => bookmark,
    })
}

#[laravel::test]
async fn saving_a_new_url_creates_a_bookmark(app: Application) -> laravel::Result<()> {
    let result = bookmarks::save(
        "https://example.com/a",
        Changes {
            title: Some("One".into()),
            notes: Some("notes".into()),
            unread: Some(true),
            tags: tags(&["Go", "web"]),
            ..Default::default()
        },
    )
    .await?;

    let Saved::Created(bookmark) = result else {
        panic!("expected a new bookmark");
    };
    assert_eq!(bookmark.url, "https://example.com/a");
    assert_eq!(bookmark.url_normalized, "https://example.com/a");
    assert_eq!(bookmark.title, "One");
    assert_eq!(bookmark.description, "");
    assert_eq!(bookmark.notes, "notes");
    assert!(bookmark.unread);
    assert_eq!(tag_names(&bookmark), ["go", "web"]);
    assert_eq!(bookmark.created_at, bookmark.updated_at);
    app.assert_database_count("bookmarks", 1).await;

    Ok(())
}

#[laravel::test]
async fn saving_the_same_page_again_merges(app: Application) -> laravel::Result<()> {
    let first = saved(
        "https://Example.com/path/?b=2&a=1",
        Changes {
            title: Some("Title".into()),
            notes: Some("notes".into()),
            tags: tags(&["Go", "web"]),
            ..Default::default()
        },
    )
    .await?;

    let result = bookmarks::save(
        "https://example.com/path?a=1&b=2",
        Changes {
            description: Some("desc".into()),
            ..Default::default()
        },
    )
    .await?;

    let Saved::Merged(second) = result else {
        panic!("expected a merge");
    };
    assert_eq!(second.id, first.id);
    assert_eq!(second.title, "Title");
    assert_eq!(second.notes, "notes");
    assert_eq!(second.description, "desc");
    assert_eq!(tag_names(&second), ["go", "web"]);
    assert_eq!(second.url, "https://Example.com/path/?b=2&a=1");
    app.assert_database_count("bookmarks", 1).await;

    Ok(())
}

#[laravel::test]
async fn merging_replaces_tags_only_when_given(_app: Application) -> laravel::Result<()> {
    let url = "https://example.com/a";
    saved(
        url,
        Changes {
            tags: tags(&["go", "web"]),
            ..Default::default()
        },
    )
    .await?;

    let kept = saved(url, Changes::default()).await?;
    assert_eq!(tag_names(&kept), ["go", "web"]);

    let replaced = saved(
        url,
        Changes {
            tags: tags(&["A,B"]),
            ..Default::default()
        },
    )
    .await?;
    assert_eq!(tag_names(&replaced), ["a", "b"]);

    let cleared = saved(
        url,
        Changes {
            tags: tags(&[]),
            ..Default::default()
        },
    )
    .await?;
    assert!(cleared.tags.is_empty());

    Ok(())
}

#[laravel::test]
async fn merging_bumps_updated_at(app: Application) -> laravel::Result<()> {
    let first = saved("https://example.com/a", Changes::default()).await?;

    app.travel(1.hour());
    let second = saved("https://example.com/a", Changes::default()).await?;

    assert_eq!(second.created_at, first.created_at);
    assert!(second.updated_at > first.updated_at);

    Ok(())
}

#[laravel::test]
async fn update_applies_only_the_given_fields(_app: Application) -> laravel::Result<()> {
    let bookmark = saved(
        "https://a.example",
        Changes {
            title: Some("A".into()),
            notes: Some("n".into()),
            ..Default::default()
        },
    )
    .await?;

    let updated = bookmarks::update(
        bookmark,
        None,
        Changes {
            title: Some("A2".into()),
            tags: tags(&["X Y"]),
            ..Default::default()
        },
    )
    .await?;

    assert_eq!(updated.title, "A2");
    assert_eq!(updated.notes, "n");
    assert_eq!(tag_names(&updated), ["x", "y"]);
    assert_eq!(updated.url, "https://a.example");

    Ok(())
}

#[laravel::test]
async fn update_rejects_a_url_another_bookmark_has(_app: Application) -> laravel::Result<()> {
    let a = saved("https://a.example", Changes::default()).await?;
    saved("https://b.example", Changes::default()).await?;

    let error = bookmarks::update(a, Some("https://B.example/"), Changes::default())
        .await
        .unwrap_err();

    assert!(error.is::<UrlTaken>());
    assert_eq!(error.status(), 409);

    Ok(())
}

#[laravel::test]
async fn update_accepts_another_spelling_of_its_own_url(_app: Application) -> laravel::Result<()> {
    let bookmark = saved("https://a.example/page", Changes::default()).await?;

    let updated = bookmarks::update(bookmark, Some("https://A.example/page/"), Changes::default()).await?;

    assert_eq!(updated.url, "https://A.example/page/");
    assert_eq!(updated.url_normalized, "https://a.example/page");

    Ok(())
}

#[laravel::test]
async fn update_can_move_a_bookmark_to_a_new_url(_app: Application) -> laravel::Result<()> {
    let bookmark = saved("https://a.example", Changes::default()).await?;

    let updated = bookmarks::update(bookmark, Some("https://c.example/New"), Changes::default()).await?;

    assert_eq!(updated.url, "https://c.example/New");
    assert_eq!(updated.url_normalized, "https://c.example/New");

    Ok(())
}

#[laravel::test]
async fn tags_are_reused_not_duplicated(app: Application) -> laravel::Result<()> {
    for url in ["https://a.example", "https://b.example"] {
        saved(
            url,
            Changes {
                tags: tags(&["go"]),
                ..Default::default()
            },
        )
        .await?;
    }

    app.assert_database_count("tags", 1).await;
    app.assert_database_count("bookmark_tag", 2).await;

    Ok(())
}
