use app::actions::tokens;
use app::models::ApiToken;
use laravel::testing::prelude::*;

#[laravel::test]
async fn a_created_token_verifies(app: Application) -> laravel::Result<()> {
    let created = tokens::create("Chrome extension").await?;

    assert!(created.plaintext.starts_with("bk_"));
    assert_eq!(created.plaintext.len(), 3 + 43);
    assert!(created.plaintext[3..].chars().all(|c| c.is_ascii_alphanumeric()));
    assert_eq!(created.token.name, "Chrome extension");
    assert_eq!(created.token.prefix, &created.plaintext[3..11]);
    assert_eq!(created.token.last_used_at, None);

    let verified = tokens::verify(&created.plaintext).await?.expect("the token verifies");
    assert_eq!(verified.id, created.token.id);

    app.assert_database_count("api_tokens", 1).await;

    Ok(())
}

#[laravel::test]
async fn only_the_hash_is_stored(_app: Application) -> laravel::Result<()> {
    let created = tokens::create("script").await?;

    assert_eq!(created.token.token_hash.len(), 64);
    assert_ne!(created.token.token_hash, created.plaintext);
    assert!(!created.token.token_hash.contains(&created.plaintext[3..]));
    assert!(!serde_json::to_string(&created.token)?.contains("token_hash"));

    Ok(())
}

#[laravel::test]
async fn tokens_are_unique(_app: Application) -> laravel::Result<()> {
    let first = tokens::create("same").await?;
    let second = tokens::create("same").await?;

    assert_ne!(first.plaintext, second.plaintext);
    assert_ne!(first.token.id, second.token.id);

    Ok(())
}

#[laravel::test]
async fn unknown_empty_and_deleted_tokens_do_not_verify(_app: Application) -> laravel::Result<()> {
    let created = tokens::create("gone").await?;

    assert!(tokens::verify("nope").await?.is_none());
    assert!(tokens::verify("").await?.is_none());
    assert!(tokens::verify(&created.plaintext[..20]).await?.is_none());
    assert!(tokens::verify(&created.plaintext.to_uppercase()).await?.is_none());

    let plaintext = created.plaintext;
    created.token.delete().await?;
    assert!(tokens::verify(&plaintext).await?.is_none());

    Ok(())
}

#[laravel::test]
async fn use_is_recorded_at_most_once_a_minute(app: Application) -> laravel::Result<()> {
    let created = tokens::create("busy").await?;

    tokens::verify(&created.plaintext).await?.unwrap();
    // As the database keeps it: to the microsecond.
    let first = ApiToken::find_or_fail(created.token.id).await?.last_used_at;
    assert!(first.is_some());

    app.travel(30.seconds());
    let soon = tokens::verify(&created.plaintext).await?.unwrap().last_used_at;
    assert_eq!(soon, first);

    app.travel(31.seconds());
    let later = tokens::verify(&created.plaintext).await?.unwrap().last_used_at;
    assert!(later > first);

    Ok(())
}
