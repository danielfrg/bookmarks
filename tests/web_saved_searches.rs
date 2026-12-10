use app::actions::bookmarks::{self, Changes};
use app::actions::saved_searches::{self, Attributes};
use app::models::{FilterUnread, SavedSearch};
use laravel::testing::prelude::*;

fn attributes(name: &str) -> Attributes {
    Attributes {
        name: name.to_owned(),
        search: String::new(),
        any_tags: Vec::new(),
        all_tags: Vec::new(),
        excluded_tags: Vec::new(),
        filter_unread: FilterUnread::Off,
    }
}

async fn tagged(url: &str, tags: &[&str]) -> laravel::Result<()> {
    let changes = Changes {
        tags: Some(tags.iter().map(|tag| (*tag).to_owned()).collect()),
        ..Default::default()
    };
    bookmarks::save(url, changes).await?;

    Ok(())
}

#[laravel::test]
async fn the_page_lists_saved_searches_in_order(app: Application) -> laravel::Result<()> {
    let first = saved_searches::create(attributes("First")).await?;
    let second = saved_searches::create(attributes("Second")).await?;
    saved_searches::reorder(&[second.id, first.id]).await?;
    tagged("https://a.test", &["zeta", "alpha"]).await?;

    app.get("/saved")
        .await
        .assert_ok()
        .assert_inertia()
        .component("SavedSearches/Index")
        .has_count("saved_searches", 2)
        .equals("saved_searches.0.name", "Second")
        .equals("saved_searches.0.order", 1)
        .equals("saved_searches.1.name", "First")
        .equals("tag_names", json!(["alpha", "zeta"]));

    Ok(())
}

#[laravel::test]
async fn creating_updating_and_deleting_redirect_to_the_page(app: Application) -> laravel::Result<()> {
    app.post("/saved-searches")
        .from("/saved")
        .json(json!({ "name": "Reading", "query": "guide", "all_tags": ["Web"], "filter_unread": "yes" }))
        .await
        .assert_redirect_to("/saved");
    let saved = SavedSearch::query().first_or_fail().await?;
    assert_eq!(saved.name, "Reading");
    assert_eq!(saved.search, "guide");
    assert_eq!(saved.all_tags.0, ["web"]);
    assert_eq!(saved.filter_unread, FilterUnread::Yes);

    app.put(format!("/saved-searches/{}", saved.id))
        .from("/saved")
        .json(json!({ "name": "Renamed" }))
        .await
        .assert_redirect_to("/saved");
    let saved = SavedSearch::find_or_fail(saved.id).await?;
    assert_eq!(saved.name, "Renamed");
    assert_eq!(saved.search, "");

    app.delete(format!("/saved-searches/{}", saved.id))
        .from("/saved")
        .await
        .assert_redirect_to("/saved");
    app.assert_database_count("saved_searches", 0).await;

    Ok(())
}

#[laravel::test]
async fn invalid_input_is_a_field_error(app: Application) {
    app.post("/saved-searches")
        .from("/saved")
        .form(json!({ "name": "" }))
        .await
        .assert_redirect_back_with_errors(&["name"]);
    app.post("/saved-searches")
        .from("/saved")
        .form(json!({ "name": "x", "query": "a and" }))
        .await
        .assert_redirect_back_with_errors(&["query"]);

    app.assert_database_count("saved_searches", 0).await;
}

#[laravel::test]
async fn reordering_redirects_to_the_page(app: Application) -> laravel::Result<()> {
    let first = saved_searches::create(attributes("First")).await?;
    let second = saved_searches::create(attributes("Second")).await?;

    app.post("/saved-searches/reorder")
        .from("/saved")
        .json(json!({ "ids": [second.id, first.id] }))
        .await
        .assert_redirect_to("/saved");

    app.get("/saved")
        .await
        .assert_inertia()
        .equals("saved_searches.0.name", "Second");

    Ok(())
}

#[laravel::test]
async fn the_list_page_applies_a_saved_search(app: Application) -> laravel::Result<()> {
    tagged("https://a.test", &["go"]).await?;
    tagged("https://b.test", &["go"]).await?;
    tagged("https://c.test", &["rust"]).await?;
    let saved = saved_searches::create(Attributes {
        all_tags: vec!["go".into()],
        ..attributes("Go")
    })
    .await?;

    app.get(format!("/?saved={}", saved.id))
        .await
        .assert_ok()
        .assert_inertia()
        .equals("filters.saved", saved.id)
        .equals("total", 2)
        .has_count("bookmarks", 2)
        .has_count("saved_searches", 1)
        .equals("saved_searches.0.name", "Go");
    app.get("/")
        .await
        .assert_inertia()
        .equals("filters.saved", json!(null))
        .equals("total", 3);
    app.get(format!("/?saved={}&page=5&sort=title_asc", saved.id))
        .await
        .assert_redirect_to(format!("/?sort=title_asc&saved={}", saved.id));

    Ok(())
}

#[laravel::test]
async fn a_saved_search_that_is_gone_is_dropped_with_a_notice(app: Application) -> laravel::Result<()> {
    tagged("https://a.test", &["go"]).await?;

    let response = app.get("/?saved=999&q=%23go").follow_redirects().await;
    response
        .assert_ok()
        .assert_inertia()
        .equals("filters.saved", json!(null))
        .equals("filters.q", "#go")
        .equals("total", 1)
        .flash("notice", "That saved search no longer exists.");

    Ok(())
}
