package migrations

import "go.laravel.com/db"

var All = []db.Migration{
	{Name: "0001_01_01_000000_create_sessions_table", Run: createSessionsTable},
	{Name: "0001_01_01_000001_create_cache_table", Run: createCacheTable},
	{Name: "0001_01_01_000002_create_jobs_table", Run: createJobsTable},
	{Name: "2026_12_09_000001_create_bookmarks_table", Run: createBookmarksTable},
	{Name: "2026_12_09_000002_create_tags_table", Run: createTagsTable},
	{Name: "2026_12_09_000003_create_bookmark_tag_table", Run: createBookmarkTagTable},
	{Name: "2026_12_09_000004_create_bookmarks_fts_table", Run: createBookmarksFtsTable},
	{Name: "2026_12_09_000005_create_api_tokens_table", Run: createAPITokensTable},
	{Name: "2026_12_09_000006_create_saved_searches_table", Run: createSavedSearchesTable},
	{Name: "2026_12_09_000007_create_archives_table", Run: createArchivesTable},
	{Name: "2026_12_09_000008_create_reader_texts_table", Run: createReaderTextsTable},
	{Name: "2026_12_09_000009_create_settings_table", Run: createSettingsTable},
	{Name: "2026_12_11_000001_adopt_earlier_database", Run: adoptEarlierDatabase},
}
