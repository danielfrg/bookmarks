package migrations

import (
	"context"

	"go.laravel.com/schema"
)

// Tokens for API clients. Only the SHA-256 of a token is stored; prefix is the start of its
// random part, for recognizing it.
func createAPITokensTable(ctx context.Context) error {
	return schema.Create(ctx, "api_tokens", func(table *schema.Blueprint) {
		table.ID()
		table.String("name")
		table.String("token_hash").Unique()
		table.String("prefix")
		table.Timestamp("created_at")
		table.Timestamp("last_used_at").Nullable()
	})
}
