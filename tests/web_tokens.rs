use app::actions::tokens;
use app::models::ApiToken;
use laravel::testing::prelude::*;

#[laravel::test]
async fn the_api_section_lists_tokens_without_their_secrets(app: Application) -> laravel::Result<()> {
    let older = tokens::create("older").await?;
    app.travel(1.minute());
    let newer = tokens::create("newer").await?;

    let page = app.get("/settings/api").await.assert_ok().assert_inertia();
    page.component("Settings/Show")
        .equals("section", "api")
        .has_count("tokens", 2)
        .equals("tokens.0.id", newer.token.id)
        .equals("tokens.0.name", "newer")
        .equals("tokens.0.prefix", newer.token.prefix.as_str())
        .equals("tokens.0.last_used_at", json!(null))
        .has("tokens.0.created_at")
        .missing("tokens.0.token_hash")
        .missing("tokens.0.token")
        .equals("tokens.1.id", older.token.id)
        .missing_flash("created_token");

    Ok(())
}

#[laravel::test]
async fn other_sections_carry_no_tokens(app: Application) -> laravel::Result<()> {
    tokens::create("client").await?;

    app.get("/settings/general").await.assert_inertia().missing("tokens");

    Ok(())
}

#[laravel::test]
async fn creating_a_token_shows_it_once(app: Application) -> laravel::Result<()> {
    let response = app
        .post("/tokens")
        .from("/settings/api")
        .form(json!({ "name": "  Chrome extension  " }))
        .follow_redirects()
        .await;
    response.assert_ok();

    let token = ApiToken::query().first_or_fail().await?;
    assert_eq!(token.name, "Chrome extension");

    let page = response.assert_inertia();
    page.component("Settings/Show")
        .equals("section", "api")
        .has_count("tokens", 1)
        .missing("tokens.0.token")
        .flash("created_token.name", "Chrome extension")
        .has_flash("created_token.token");

    Ok(())
}

#[laravel::test]
async fn the_shown_token_works_and_is_not_shown_again(app: Application) -> laravel::Result<()> {
    let created = app
        .post("/tokens")
        .from("/settings/api")
        .form(json!({ "name": "script" }))
        .await;
    created.assert_redirect_to("/settings/api");

    let after = app.get("/settings/api").with_cookies_from(&created).await;
    let page = serde_json::to_value(after.assert_inertia().page())?;
    let plaintext = page["flash"]["created_token"]["token"]
        .as_str()
        .expect("the token is flashed to the next page");
    assert!(plaintext.starts_with("bk_"));
    assert!(tokens::verify(plaintext).await?.is_some());

    app.get("/settings/api")
        .with_cookies_from(&after)
        .await
        .assert_inertia()
        .missing_flash("created_token");

    Ok(())
}

#[laravel::test]
async fn a_token_needs_a_name(app: Application) {
    let too_long = "a".repeat(101);

    for name in ["", "   ", too_long.as_str()] {
        app.post("/tokens")
            .from("/settings/api")
            .form(json!({ "name": name }))
            .await
            .assert_redirect_back_with_errors(&["name"]);
    }
    app.post("/tokens")
        .from("/settings/api")
        .form(json!({ "name": "a".repeat(100) }))
        .await
        .assert_redirect_to("/settings/api");

    app.assert_database_count("api_tokens", 1).await;
}

#[laravel::test]
async fn tokens_may_share_a_name(app: Application) {
    for _ in 0..2 {
        app.post("/tokens")
            .from("/settings/api")
            .form(json!({ "name": "same" }))
            .await
            .assert_redirect_to("/settings/api");
    }

    app.get("/settings/api")
        .await
        .assert_inertia()
        .has_count("tokens", 2)
        .satisfies("tokens", |tokens: Vec<serde_json::Value>| {
            tokens[0]["id"] != tokens[1]["id"] && tokens[0]["prefix"] != tokens[1]["prefix"]
        });
}

#[laravel::test]
async fn revoking_removes_the_token_and_its_access(app: Application) -> laravel::Result<()> {
    let created = tokens::create("gone").await?;
    app.get("/api/tags").token(&created.plaintext).await.assert_ok();

    app.delete(format!("/tokens/{}", created.token.id))
        .from("/settings/api")
        .await
        .assert_redirect_to("/settings/api");

    app.assert_database_count("api_tokens", 0).await;
    app.get("/api/tags")
        .token(&created.plaintext)
        .await
        .assert_unauthorized();
    app.delete("/tokens/999").await.assert_not_found();

    Ok(())
}
