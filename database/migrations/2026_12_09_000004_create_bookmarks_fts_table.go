package migrations

import (
	"context"

	"go.laravel.com/db"
)

// The full-text index; rowid is the bookmark id. Rows are written by the search service, not by
// triggers, because tags and reader text live in other tables.
func createBookmarksFtsTable(ctx context.Context) error {
	// FTS5 is SQLite's; another database needs its own index and its own search service...
	if db.From(ctx).Dialect() != db.SQLite {
		return nil
	}

	_, err := db.Exec(ctx,
		"CREATE VIRTUAL TABLE bookmarks_fts USING fts5("+
			"title, description, notes, url, tags, reader, "+
			"tokenize = 'unicode61 remove_diacritics 2')",
	)

	return err
}
