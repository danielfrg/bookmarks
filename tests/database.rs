use laravel::db;
use laravel::testing::prelude::*;

#[laravel::test]
async fn the_database_uses_rollback_journaling(_app: Application) {
    let mode = db::query!("PRAGMA journal_mode").scalar::<String>().await.unwrap();

    assert_eq!(mode.as_deref(), Some("delete"));
}
