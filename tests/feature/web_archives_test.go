package feature_test

import (
	"fmt"
	"testing"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/webtest"

	"app/database/factories"
	"app/models"
	"app/tests"
)

func TestTheDetailsDialogListsArchivesNewestFirst(t *testing.T) {
	client := tests.New(t)
	bookmark := client.Create(factories.Bookmark)
	older := pageArchive(t, client, bookmark, models.SourceServer)
	client.Travel(time.Minute)
	newer := pageArchive(t, client, bookmark, models.SourceExtension)

	client.Get(listURL("view=%d", bookmark.ID)).
		AssertInertiaMatches(propCount("viewing.archives", 2)).
		AssertProp("viewing.archives.0.id", newer.ID).
		AssertProp("viewing.archives.0.source", "extension").
		AssertProp("viewing.archives.0.view_url", fmt.Sprintf("/archives/%d", newer.ID)).
		AssertProp("viewing.archives.1.id", older.ID).
		AssertPropMissing("viewing.archives.0.file_name").
		AssertProp("viewing.bookmark.archive_count", 2).
		AssertProp("viewing.bookmark.latest_archive_url", fmt.Sprintf("/archives/%d", newer.ID)).
		AssertProp("bookmarks.0.archive_count", 2)
	client.Get("/?view=999").AssertInertiaMatches(propCount("viewing.archives", 0))
}

func TestUploadingFromTheDialogKeepsItOpen(t *testing.T) {
	client := tests.New(t)
	bookmark := client.Create(factories.Bookmark)

	client.From(listURL("view=%d", bookmark.ID)).
		Upload(fmt.Sprintf("/bookmarks/%[1]d/archives?view=%[1]d", bookmark.ID), nil, webtest.File{
			Field:   "file",
			Name:    "paper.pdf",
			Content: []byte("%PDF-1.4"),
		}).
		AssertRedirect(listURL("view=%d", bookmark.ID))

	client.AssertDatabaseHas("archives", db.Values{
		"bookmark_id":  bookmark.ID,
		"source":       "upload",
		"content_type": "application/pdf",
		"display_name": "paper.pdf",
	})
}

func TestDeletingFromTheDialogKeepsItOpen(t *testing.T) {
	client := tests.New(t)
	bookmark := client.Create(factories.Bookmark)
	archive := pageArchive(t, client, bookmark, models.SourceUpload)

	client.From(listURL("view=%d", bookmark.ID)).
		Delete(fmt.Sprintf("/archives/%d?view=%d", archive.ID, bookmark.ID)).
		AssertRedirect(listURL("view=%d", bookmark.ID))

	client.AssertDatabaseCount("archives", 0)
	client.Get(fmt.Sprintf("/archives/%d", archive.ID)).AssertNotFound()
}
