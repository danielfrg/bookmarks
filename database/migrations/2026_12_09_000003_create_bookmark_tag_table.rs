use laravel::db::Transaction;

pub async fn migrate(tx: &mut Transaction<'_>) -> laravel::Result<()> {
    tx.schema()
        .create("bookmark_tag", |table| {
            table.foreign_id("bookmark_id").constrained().cascade_on_delete();
            table.foreign_id("tag_id").constrained().cascade_on_delete();

            table.unique(["bookmark_id", "tag_id"]);
            table.index(["tag_id"]);
        })
        .await
}
