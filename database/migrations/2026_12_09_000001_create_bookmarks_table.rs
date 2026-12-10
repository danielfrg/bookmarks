use laravel::db::Transaction;

pub async fn migrate(tx: &mut Transaction<'_>) -> laravel::Result<()> {
    tx.schema()
        .create("bookmarks", |table| {
            table.id();
            table.text("url");
            table.text("url_normalized").unique();
            table.text("title").default("");
            table.text("description").default("");
            table.text("notes").default("");
            table.boolean("unread").default(false);
            table.string("favicon_file").nullable();
            table.string("preview_file").nullable();
            table.text("web_archive_url").nullable();
            table.timestamps();

            table.index(["created_at"]);
        })
        .await
}
