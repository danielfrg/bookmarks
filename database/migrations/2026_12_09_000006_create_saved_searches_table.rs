use laravel::db::Transaction;

pub async fn migrate(tx: &mut Transaction<'_>) -> laravel::Result<()> {
    tx.schema()
        .create("saved_searches", |table| {
            table.id();
            table.string("name");
            table.text("search").default("");
            table.json("any_tags");
            table.json("all_tags");
            table.json("excluded_tags");
            table.string("filter_unread").default("off");
            table.integer("sort_order").default(0);
            table.timestamps();
        })
        .await
}
