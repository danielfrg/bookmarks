package migrations

import (
	"context"
	"fmt"

	"go.laravel.com/db"
)

// A database written by an earlier version of the app has the same tables, with two differences
// in what the rows hold. Its timestamps read 2026-12-11T15:42:47.577416+00:00 where this version
// writes 2026-12-11 15:42:47.577416, and SQLite compares them as text, so the two must not mix.
// Its queued jobs, sessions and cache entries are in that version's own encoding. On a new
// database there is nothing to change.
func adoptEarlierDatabase(ctx context.Context) error {
	timestamps := map[string][]string{
		"bookmarks":      {"created_at", "updated_at"},
		"saved_searches": {"created_at", "updated_at"},
		"settings":       {"created_at", "updated_at"},
		"api_tokens":     {"created_at", "last_used_at"},
		"archives":       {"created_at"},
		"reader_texts":   {"extracted_at"},
	}
	for table, columns := range timestamps {
		for _, column := range columns {
			query := fmt.Sprintf(
				"update %[1]s set %[2]s = replace(replace(replace(%[2]s, 'T', ' '), '+00:00', ''), 'Z', '') where %[2]s like '%%T%%'",
				table, column,
			)
			if _, err := db.Exec(ctx, query); err != nil {
				return err
			}
		}
	}

	for _, table := range []string{"jobs", "job_batches", "job_batch_jobs", "sessions", "cache", "cache_locks"} {
		if _, err := db.Exec(ctx, "delete from "+table); err != nil {
			return err
		}
	}

	return nil
}
