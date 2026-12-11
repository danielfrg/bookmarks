package migrations

import (
	"context"

	"go.laravel.com/schema"
)

// Markdown extracted from a bookmark's latest readable archive, one row per bookmark. The
// bookmark carries the status, so lists do not load the text.
func createReaderTextsTable(ctx context.Context) error {
	err := schema.Create(ctx, "reader_texts", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("bookmark_id").Constrained().CascadeOnDelete()
		table.ForeignID("archive_id").Nullable().Constrained().NullOnDelete()
		table.String("status")
		table.Text("title").Default("")
		table.LongText("markdown").Default("")
		table.Text("error").Default("")
		table.Integer("word_count").Default(0)
		table.Timestamp("extracted_at")

		table.Unique("bookmark_id")
	})
	if err != nil {
		return err
	}

	return schema.Alter(ctx, "bookmarks", func(table *schema.Blueprint) {
		table.String("reader_status").Default("none")
	})
}
