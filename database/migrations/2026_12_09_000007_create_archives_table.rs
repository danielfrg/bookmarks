use laravel::db::Transaction;

/// Saved copies of a bookmark's page. The files themselves are on disk; `file_name` is their path
/// under the archives directory.
pub async fn migrate(tx: &mut Transaction<'_>) -> laravel::Result<()> {
    tx.schema()
        .create("archives", |table| {
            table.id();
            table.foreign_id("bookmark_id").constrained().cascade_on_delete();
            table.string("source");
            table.string("content_type").default("");
            table.string("file_name");
            table.string("display_name").default("");
            table.big_integer("file_size").default(0);
            table.timestamp("created_at");

            table.index(["bookmark_id"]);
        })
        .await
}
