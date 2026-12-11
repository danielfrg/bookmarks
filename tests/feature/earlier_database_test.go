package feature_test

import (
	"slices"
	"testing"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"

	"app/actions"
	"app/database/migrations"
	"app/models"
	"app/tests"
)

const (
	earlierTimestamp = "2026-12-11T15:42:47.577416+00:00"
	adoptedTimestamp = "2026-12-11 15:42:47.577416"
)

func adoptEarlierDatabase(t *testing.T, client *laraveltest.Client) {
	t.Helper()

	i := slices.IndexFunc(migrations.All, func(migration db.Migration) bool {
		return migration.Name == "2026_12_11_000001_adopt_earlier_database"
	})
	if i < 0 {
		t.Fatal("the migration is not registered")
	}
	if err := migrations.All[i].Run(client.Context()); err != nil {
		t.Fatal(err)
	}
}

func TestAnEarlierDatabaseIsAdopted(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	exec := func(query string, args ...any) int64 {
		t.Helper()

		result, err := db.Exec(ctx, query, args...)
		if err != nil {
			t.Fatal(err)
		}
		id, err := result.LastInsertId()
		if err != nil {
			t.Fatal(err)
		}

		return id
	}
	stored := func(table, column string, id int64) *string {
		t.Helper()

		// Concatenated, so the driver hands back the text as it is stored.
		value, err := db.SelectOne[*string](ctx, "SELECT '' || "+column+" FROM "+table+" WHERE id = ?", id)
		if err != nil {
			t.Fatal(err)
		}

		return value
	}

	earlier := earlierTimestamp
	bookmarkID := exec(
		`INSERT INTO bookmarks (url, url_normalized, title, created_at, updated_at) VALUES (?, ?, ?, ?, ?)`,
		"https://example.com/old", "https://example.com/old", "The T in a Title stays", earlier, "2026-12-11T16:00:00Z",
	)
	archiveID := exec(
		`INSERT INTO archives (bookmark_id, source, content_type, file_name, created_at) VALUES (?, ?, ?, ?, ?)`,
		bookmarkID, "import", "text/html", "1/old.gz", earlier,
	)
	usedTokenID := exec(
		`INSERT INTO api_tokens (name, token_hash, prefix, created_at, last_used_at) VALUES (?, ?, ?, ?, ?)`,
		"used", "hash-1", "abcdefgh", earlier, earlier,
	)
	unusedTokenID := exec(
		`INSERT INTO api_tokens (name, token_hash, prefix, created_at) VALUES (?, ?, ?, ?)`,
		"unused", "hash-2", "ijklmnop", earlier,
	)
	savedSearchID := exec(
		`INSERT INTO saved_searches (name, any_tags, all_tags, excluded_tags, created_at, updated_at) VALUES (?, '[]', '[]', '[]', ?, ?)`,
		"Reading", earlier, earlier,
	)
	settingsID := exec(
		`INSERT INTO settings (id, default_unread, items_per_page, favicons_enabled, previews_enabled, wayback_enabled, auto_tag_rules, created_at, updated_at)
		 VALUES (1, 1, 50, 1, 1, 0, '', ?, ?)`,
		earlier, earlier,
	)
	readerTextID := exec(
		`INSERT INTO reader_texts (bookmark_id, archive_id, status, markdown, extracted_at) VALUES (?, ?, ?, ?, ?)`,
		bookmarkID, archiveID, "ok", "Text", earlier,
	)
	exec(
		`INSERT INTO jobs (queue, payload, available_at, created_at) VALUES (?, ?, ?, ?)`,
		"default", `{"job":"FetchMetadata"}`, earlier, earlier,
	)
	exec(`INSERT INTO sessions (id, payload, last_activity) VALUES (?, ?, ?)`, "session", "{}", earlier)
	exec(`INSERT INTO cache (key, value, expiration) VALUES (?, ?, ?)`, "key", "value", earlier)

	adoptEarlierDatabase(t, client)

	for _, timestamp := range []struct {
		table, column string
		id            int64
	}{
		{"bookmarks", "created_at", bookmarkID},
		{"archives", "created_at", archiveID},
		{"api_tokens", "created_at", usedTokenID},
		{"api_tokens", "last_used_at", usedTokenID},
		{"api_tokens", "created_at", unusedTokenID},
		{"saved_searches", "created_at", savedSearchID},
		{"saved_searches", "updated_at", savedSearchID},
		{"settings", "created_at", settingsID},
		{"settings", "updated_at", settingsID},
		{"reader_texts", "extracted_at", readerTextID},
	} {
		got := stored(timestamp.table, timestamp.column, timestamp.id)
		if got == nil || *got != adoptedTimestamp {
			t.Errorf("%s.%s holds %v, want %s", timestamp.table, timestamp.column, got, adoptedTimestamp)
		}
	}
	if got := stored("bookmarks", "updated_at", bookmarkID); got == nil || *got != "2026-12-11 16:00:00" {
		t.Errorf("bookmarks.updated_at holds %v, want 2026-12-11 16:00:00", got)
	}
	if got := stored("api_tokens", "last_used_at", unusedTokenID); got != nil {
		t.Errorf("an unused token was last used at %s", *got)
	}
	client.AssertDatabaseEmpty("jobs")
	client.AssertDatabaseEmpty("sessions")
	client.AssertDatabaseEmpty("cache")

	added := time.Date(2026, 12, 11, 15, 42, 47, 577416000, time.UTC)
	old, err := model.Query[models.Bookmark]().Scope(models.Detailed).Find(ctx, bookmarkID)
	if err != nil {
		t.Fatal(err)
	}
	if !old.CreatedAt.Equal(added) || !old.UpdatedAt.Equal(time.Date(2026, 12, 11, 16, 0, 0, 0, time.UTC)) {
		t.Errorf("the bookmark was created at %v and updated at %v", old.CreatedAt, old.UpdatedAt)
	}
	if old.Title != "The T in a Title stays" {
		t.Errorf("the title is %q", old.Title)
	}
	if len(old.Archives) != 1 || !old.Archives[0].CreatedAt.Equal(added) {
		t.Errorf("the archives are %+v", old.Archives)
	}
	token, err := model.Find[models.APIToken](ctx, usedTokenID)
	if err != nil {
		t.Fatal(err)
	}
	if !token.CreatedAt.Equal(added) || token.LastUsedAt == nil || !token.LastUsedAt.Equal(added) {
		t.Errorf("the token was created at %v and used at %v", token.CreatedAt, token.LastUsedAt)
	}
	savedSearch, err := model.Find[models.SavedSearch](ctx, savedSearchID)
	if err != nil {
		t.Fatal(err)
	}
	if !savedSearch.CreatedAt.Equal(added) || !savedSearch.UpdatedAt.Equal(added) {
		t.Errorf("the saved search was created at %v and updated at %v", savedSearch.CreatedAt, savedSearch.UpdatedAt)
	}
	settings, err := models.CurrentSettings(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if !settings.CreatedAt.Equal(added) || !settings.DefaultUnread || settings.ItemsPerPage != 50 {
		t.Errorf("the settings are %+v", settings)
	}
	readerText, err := model.Find[models.ReaderText](ctx, readerTextID)
	if err != nil {
		t.Fatal(err)
	}
	if !readerText.ExtractedAt.Equal(added) {
		t.Errorf("the reader text was extracted at %v", readerText.ExtractedAt)
	}

	// Later the same day: as text, the earlier format would sort after it.
	client.TravelTo(time.Date(2026, 12, 11, 18, 0, 0, 0, time.UTC))
	fresh := mustSave(t, client, "https://example.com/new", actions.BookmarkChanges{})
	newestFirst, err := model.Query[models.Bookmark]().Scope(models.Sorted(models.AddedDesc)).Pluck[int64](ctx, "id")
	if err != nil {
		t.Fatal(err)
	}
	if want := []int64{fresh.ID, old.ID}; !slices.Equal(newestFirst, want) {
		t.Errorf("newest first is %v, want %v", newestFirst, want)
	}
	if !fresh.Unread {
		t.Error("the new bookmark did not take the earlier settings")
	}
}

func TestAdoptingADatabaseOfThisVersionChangesNothing(t *testing.T) {
	client := tests.New(t)
	client.TravelTo(time.Date(2026, 12, 11, 18, 0, 0, 123456000, time.UTC))
	bookmark := mustSave(t, client, "https://example.com/a", actions.BookmarkChanges{Title: new("Title")})

	adoptEarlierDatabase(t, client)

	stored, err := db.SelectOne[string](client.Context(), "SELECT '' || created_at FROM bookmarks WHERE id = ?", bookmark.ID)
	if err != nil {
		t.Fatal(err)
	}
	if stored != "2026-12-11 18:00:00.123456" {
		t.Errorf("bookmarks.created_at holds %s", stored)
	}
	if after := mustFind(t, client, bookmark.ID); !after.CreatedAt.Equal(bookmark.CreatedAt) || !after.UpdatedAt.Equal(bookmark.UpdatedAt) {
		t.Errorf("created at %v and updated at %v, was %v and %v", after.CreatedAt, after.UpdatedAt, bookmark.CreatedAt, bookmark.UpdatedAt)
	}
}
