package feature_test

import (
	"os"
	"path/filepath"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/laraveltest"

	"app/actions"
	"app/bootstrap"
	"app/tests"
)

// The database lives on NFS, where WAL does not work. The other tests run on an in-memory
// database, so this one opens a file the way the app does and asks the connection.
func TestADatabaseFileUsesRollbackJournaling(t *testing.T) {
	directory := t.TempDir()
	file := filepath.Join(directory, "database.sqlite")
	client := laraveltest.New(t, bootstrap.Options(), laraveltest.Env(map[string]string{
		"BOOKMARKS_DATA_DIR": t.TempDir(),
		"DATABASE_URL":       "sqlite://" + file,
		"QUEUE_CONNECTION":   "discard",
	}))
	client.Command("migrate --force").AssertSuccessful()

	mustSave(t, client, "https://example.com/a", actions.BookmarkChanges{Tags: &[]string{"go"}})

	pragma := func(name string) string {
		t.Helper()

		value, err := db.SelectOne[string](client.Context(), "PRAGMA "+name)
		if err != nil {
			t.Fatal(err)
		}

		return value
	}
	if mode := pragma("journal_mode"); mode != "delete" {
		t.Errorf("the journal mode is %s, want delete", mode)
	}
	if timeout := pragma("busy_timeout"); timeout != "5000" {
		t.Errorf("the busy timeout is %s, want 5000", timeout)
	}
	if foreignKeys := pragma("foreign_keys"); foreignKeys != "1" {
		t.Errorf("foreign keys are %s, want 1", foreignKeys)
	}

	client.AssertDatabaseCount("bookmarks", 1)
	entries, err := os.ReadDir(directory)
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		if entry.Name() != "database.sqlite" && entry.Name() != "database.sqlite-journal" {
			t.Errorf("%s is beside the database: only a rollback journal may be", entry.Name())
		}
	}
}

func TestTestsRunOnADatabaseInMemory(t *testing.T) {
	client := tests.New(t)

	mode, err := db.SelectOne[string](client.Context(), "PRAGMA journal_mode")
	if err != nil {
		t.Fatal(err)
	}

	if mode != "memory" {
		t.Errorf("the journal mode is %s, want memory", mode)
	}
}
