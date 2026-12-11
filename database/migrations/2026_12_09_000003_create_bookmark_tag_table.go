package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func createBookmarkTagTable(ctx context.Context) error {
	return schema.Create(ctx, "bookmark_tag", func(table *schema.Blueprint) {
		table.ForeignID("bookmark_id").Constrained().CascadeOnDelete()
		table.ForeignID("tag_id").Constrained().CascadeOnDelete()

		table.Unique("bookmark_id", "tag_id")
		table.Index("tag_id")
	})
}
