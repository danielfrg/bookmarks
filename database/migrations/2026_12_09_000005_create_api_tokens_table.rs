use laravel::db::Transaction;

/// Tokens for API clients. Only the SHA-256 of a token is stored; `prefix` is the start of its
/// random part, for recognizing it.
pub async fn migrate(tx: &mut Transaction<'_>) -> laravel::Result<()> {
    tx.schema()
        .create("api_tokens", |table| {
            table.id();
            table.string("name");
            table.string("token_hash").unique();
            table.string("prefix");
            table.timestamp("created_at");
            table.timestamp("last_used_at").nullable();
        })
        .await
}
