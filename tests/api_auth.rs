use app::actions::tokens;
use laravel::testing::prelude::*;

#[laravel::test]
async fn the_api_needs_a_token(app: Application) {
    app.get("/api/bookmarks")
        .await
        .assert_unauthorized()
        .assert_json(json!({ "message": "An API token is required." }));
    app.get("/api/tags").await.assert_unauthorized();
    app.get("/api/bookmarks/check?url=https://example.com")
        .await
        .assert_unauthorized();
    app.post("/api/bookmarks")
        .json(json!({ "url": "https://example.com/a" }))
        .await
        .assert_unauthorized();
    app.delete("/api/bookmarks/1").await.assert_unauthorized();

    app.assert_database_count("bookmarks", 0).await;
}

#[laravel::test]
async fn bearer_and_token_schemes_are_accepted(app: Application) -> laravel::Result<()> {
    let token = tokens::create("client").await?.plaintext;

    for scheme in ["Bearer", "bearer", "BEARER", "Token", "token"] {
        app.get("/api/tags")
            .header("authorization", format!("{scheme} {token}"))
            .await
            .assert_ok();
    }
    app.get("/api/tags")
        .header("authorization", format!("  Bearer   {token}  "))
        .await
        .assert_ok();
    app.post("/api/bookmarks?capture=none")
        .header("authorization", format!("Bearer {token}"))
        .header("origin", "chrome-extension://abc")
        .json(json!({ "url": "https://example.com/a" }))
        .await
        .assert_created();

    Ok(())
}

#[laravel::test]
async fn bad_tokens_are_rejected(app: Application) -> laravel::Result<()> {
    let token = tokens::create("client").await?.plaintext;

    let bad = [
        "Bearer nope".to_owned(),
        "Bearer ".to_owned(),
        "Bearer".to_owned(),
        format!("Basic {token}"),
        "Basic xyz".to_owned(),
        token.clone(),
        format!("Bearer {token}x"),
    ];
    for header in bad {
        app.get("/api/tags")
            .header("authorization", &header)
            .await
            .assert_unauthorized();
        app.post("/api/bookmarks")
            .header("authorization", &header)
            .json(json!({ "url": "https://example.com/a" }))
            .await
            .assert_unauthorized();
    }
    app.get("/api/tags")
        .token("nope")
        .await
        .assert_json(json!({ "message": "The API token is not valid." }));

    app.assert_database_count("bookmarks", 0).await;

    Ok(())
}

#[laravel::test]
async fn a_revoked_token_stops_working(app: Application) -> laravel::Result<()> {
    let created = tokens::create("gone").await?;
    app.get("/api/tags").token(&created.plaintext).await.assert_ok();

    created.token.delete().await?;

    app.get("/api/tags")
        .token(&created.plaintext)
        .await
        .assert_unauthorized();

    Ok(())
}

#[laravel::test]
async fn using_a_token_records_when(app: Application) -> laravel::Result<()> {
    let created = tokens::create("client").await?;

    app.get("/api/tags").token(&created.plaintext).await.assert_ok();

    let used = tokens::verify(&created.plaintext).await?.unwrap().last_used_at;
    assert!(used.is_some());

    Ok(())
}

#[laravel::test]
async fn unknown_api_paths(app: Application) -> laravel::Result<()> {
    let token = tokens::create("client").await?.plaintext;

    app.get("/api/nope").token(&token).await.assert_not_found();
    app.get("/api/tokens").token(&token).await.assert_not_found();
    app.post("/api/tokens")
        .token(&token)
        .json(json!({ "name": "x" }))
        .await
        .assert_not_found();

    Ok(())
}

#[laravel::test]
async fn the_web_ui_and_health_checks_need_no_token(app: Application) {
    app.get("/").await.assert_ok();
    app.get("/tags").await.assert_ok();
    app.get("/healthz").await.assert_ok();
    app.get("/readyz").await.assert_ok();
}
