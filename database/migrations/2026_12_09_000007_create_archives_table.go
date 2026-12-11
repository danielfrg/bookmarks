package migrations

import (
	"context"

	"go.laravel.com/schema"
)

// Saved copies of a bookmark's page. The files themselves are on disk; file_name is their path
// under the archives directory.
func createArchivesTable(ctx context.Context) error {
	return schema.Create(ctx, "archives", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("bookmark_id").Constrained().CascadeOnDelete()
		table.String("source")
		table.String("content_type").Default("")
		table.String("file_name")
		table.String("display_name").Default("")
		table.BigInteger("file_size").Default(0)
		table.Timestamp("created_at")

		table.Index("bookmark_id")
	})
}
