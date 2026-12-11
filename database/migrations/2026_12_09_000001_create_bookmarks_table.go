package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func createBookmarksTable(ctx context.Context) error {
	return schema.Create(ctx, "bookmarks", func(table *schema.Blueprint) {
		table.ID()
		table.Text("url")
		table.Text("url_normalized").Unique()
		table.Text("title").Default("")
		table.Text("description").Default("")
		table.Text("notes").Default("")
		table.Boolean("unread").Default(false)
		table.String("favicon_file").Nullable()
		table.String("preview_file").Nullable()
		table.Text("web_archive_url").Nullable()
		table.Timestamps()

		table.Index("created_at")
	})
}
