use laravel::db::Transaction;

/// One row: the app's settings.
pub async fn migrate(tx: &mut Transaction<'_>) -> laravel::Result<()> {
    tx.schema()
        .create("settings", |table| {
            table.id();
            table.boolean("default_unread");
            table.integer("items_per_page");
            table.boolean("favicons_enabled");
            table.boolean("previews_enabled");
            table.boolean("wayback_enabled");
            table.text("auto_tag_rules");
            table.timestamps();
        })
        .await
}
