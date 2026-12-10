use laravel::db::Transaction;

/// Markdown extracted from a bookmark's latest readable archive, one row per bookmark. The
/// bookmark carries the status, so lists do not load the text.
pub async fn migrate(tx: &mut Transaction<'_>) -> laravel::Result<()> {
    tx.schema()
        .create("reader_texts", |table| {
            table.id();
            table.foreign_id("bookmark_id").constrained().cascade_on_delete();
            table.foreign_id("archive_id").nullable().constrained().null_on_delete();
            table.string("status");
            table.text("title").default("");
            table.long_text("markdown").default("");
            table.text("error").default("");
            table.integer("word_count").default(0);
            table.timestamp("extracted_at");

            table.unique(["bookmark_id"]);
        })
        .await?;

    tx.schema()
        .alter("bookmarks", |table| {
            table.string("reader_status").default("none");
        })
        .await
}
