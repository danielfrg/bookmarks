use laravel::db::{Driver, Transaction};

/// The full-text index; rowid is the bookmark id. Rows are written by the search service, not by
/// triggers, because tags and reader text live in other tables.
pub async fn migrate(tx: &mut Transaction<'_>) -> laravel::Result<()> {
    // FTS5 is SQLite's; another database needs its own index and its own search service...
    if tx.driver() != Driver::Sqlite {
        return Ok(());
    }

    tx.query(
        "CREATE VIRTUAL TABLE bookmarks_fts USING fts5(\
            title, description, notes, url, tags, reader, \
            tokenize = 'unicode61 remove_diacritics 2')",
    )
    .statement()
    .await?;

    Ok(())
}
