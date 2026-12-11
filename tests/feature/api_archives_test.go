package feature_test

import (
	"fmt"
	"net/url"
	"os"
	"testing"
	"time"

	"go.laravel.com/httpclienttest"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/webtest"

	"app/models"
)

const archivedPage = "<!doctype html><html><head><title>Saved</title></head><body><p>Hello archive</p></body></html>"

func htmlArchive() webtest.File {
	return webtest.File{Field: "file", Name: "page.html", Content: []byte(archivedPage)}
}

func archivedBookmark(api *laraveltest.Client) int64 {
	return apiID(apiSave(api, object{"url": "https://example.com/a", "title": "Findable"}))
}

func archivesPath(bookmarkID int64) string {
	return fmt.Sprintf("/api/bookmarks/%d/archives", bookmarkID)
}

func uploadArchive(api *laraveltest.Client, bookmarkID int64, source string) object {
	return api.Upload(archivesPath(bookmarkID), url.Values{"source": {source}}, htmlArchive()).
		AssertCreated().
		JSON[object]()
}

func storedArchive(t *testing.T, client *laraveltest.Client, archive object) models.Archive {
	t.Helper()

	stored, err := model.Find[models.Archive](client.Context(), apiID(archive))
	if err != nil {
		t.Fatal(err)
	}

	return stored
}

func TestAnUploadedArchiveIsStoredListedAndServed(t *testing.T) {
	client, api := newAPI(t)
	id := archivedBookmark(api)

	res := api.Upload(archivesPath(id), url.Values{"source": {"extension"}}, htmlArchive()).AssertCreated()
	archive := res.JSON[object]()
	assertKeys(t, res,
		"id",
		"source",
		"content_type",
		"display_name",
		"file_size",
		"created_at",
		"view_url",
		"download_url",
	)
	viewURL := fmt.Sprintf("/archives/%d", apiID(archive))
	downloadURL := fmt.Sprintf("/archives/%d/download", apiID(archive))
	res.AssertJSON(object{
		"source":       "extension",
		"content_type": "text/html",
		"display_name": "page.html",
		"file_size":    len(archivedPage),
		"view_url":     viewURL,
		"download_url": downloadURL,
	})

	api.GetJSON(archivesPath(id)).
		AssertOK().
		AssertJSONCount("", 1).
		AssertJSON([]any{object{"id": apiID(archive)}})

	client.Get(viewURL).
		AssertOK().
		AssertSee("Hello archive").
		AssertHeader("Content-Type", "text/html; charset=utf-8").
		AssertHeader("Content-Security-Policy", "sandbox allow-scripts").
		AssertHeader("X-Content-Type-Options", "nosniff").
		AssertHeader("Cache-Control", "private, max-age=3600").
		AssertHeaderMissing("Set-Cookie")
	client.Get(downloadURL).
		AssertOK().
		AssertSee("Hello archive").
		AssertHeader("Content-Disposition", fmt.Sprintf(`attachment; filename="bookmark-%d-%d.html"`, id, apiID(archive))).
		AssertHeader("Content-Security-Policy", "default-src 'none'; sandbox")
}

func TestTheBookmarkReportsItsArchives(t *testing.T) {
	client, api := newAPI(t)
	httpclienttest.New(client)
	id := archivedBookmark(api)
	path := bookmarkPath(id)

	api.GetJSON(path).
		AssertJSON(object{"archive_count": 0, "basic_capture_only": false, "latest_archive_url": ""})
	assertEqual(t, "bookmarks without an archive", apiCount(api, "/api/bookmarks?q=!noarchive"), 1)

	basic := uploadArchive(api, id, "server")
	api.GetJSON(path).AssertJSON(object{
		"archive_count":      1,
		"basic_capture_only": true,
		"latest_archive_url": basic["view_url"],
	})
	assertEqual(t, "bookmarks with only a basic capture", apiCount(api, "/api/bookmarks?q=!basic"), 1)
	assertEqual(t, "bookmarks without an archive", apiCount(api, "/api/bookmarks?q=!noarchive"), 0)
	api.GetJSON("/api/bookmarks/check?url=https://example.com/a").
		AssertJSON(object{"basic_capture_only": true})

	client.Travel(time.Minute)
	full := uploadArchive(api, id, "extension")
	api.GetJSON(path).AssertJSON(object{
		"archive_count":      2,
		"basic_capture_only": false,
		"latest_archive_url": full["view_url"],
	})
	assertEqual(t, "bookmarks with only a basic capture", apiCount(api, "/api/bookmarks?q=!basic"), 0)
	api.GetJSON(archivesPath(id)).
		AssertJSON([]any{object{"id": apiID(full)}, object{"id": apiID(basic)}})
}

func TestUploadsAreValidated(t *testing.T) {
	client, api := newAPI(t)
	id := archivedBookmark(api)
	path := archivesPath(id)

	api.Upload(path, url.Values{"source": {"upload"}}).AssertUnprocessable().AssertInvalid("file")
	api.Upload(path, url.Values{"source": {"import"}}, htmlArchive()).AssertUnprocessable().AssertInvalid("source")
	api.Upload(path, url.Values{"source": {"bogus"}}, htmlArchive()).AssertUnprocessable().AssertInvalid("source")
	api.Upload("/api/bookmarks/999/archives", nil, htmlArchive()).AssertNotFound()
	client.Upload(path, nil, htmlArchive()).AssertUnauthorized()

	client.AssertDatabaseCount("archives", 0)
}

func TestTheSourceDefaultsToUploadAndTheTypeIsSniffed(t *testing.T) {
	_, api := newAPI(t)
	path := archivesPath(archivedBookmark(api))

	api.Upload(path, nil, webtest.File{Field: "file", Name: `C:\Users\me\page.html`, Content: []byte(archivedPage)}).
		AssertCreated().
		AssertJSON(object{"source": "upload", "content_type": "text/html", "display_name": "page.html"})
	api.Upload(path, nil, webtest.File{Field: "file", Name: "doc", Content: []byte("%PDF-1.4 minimal")}).
		AssertCreated().
		AssertJSON(object{"content_type": "application/pdf"})
}

func TestAnArchiveOverTheLimitIsRefused(t *testing.T) {
	client, api := newAPI(t, laraveltest.Env(map[string]string{"BOOKMARKS_MAX_UPLOAD_MB": "0"}))
	id := archivedBookmark(api)

	api.Upload(archivesPath(id), nil, htmlArchive()).AssertStatus(413)

	client.AssertDatabaseCount("archives", 0)
}

func TestDeletingAnArchiveRemovesItsFile(t *testing.T) {
	client, api := newAPI(t)
	id := archivedBookmark(api)
	archive := uploadArchive(api, id, "extension")
	file := dataFile(client, "archives", storedArchive(t, client, archive).FileName)
	if _, err := os.Stat(file); err != nil {
		t.Fatalf("the archive's file is not stored: %v", err)
	}

	api.DeleteJSON(fmt.Sprintf("/api/archives/%d", apiID(archive))).AssertNoContent()

	if _, err := os.Stat(file); !os.IsNotExist(err) {
		t.Errorf("the archive's file is still there: %v", err)
	}
	client.Get(archive["view_url"].(string)).AssertNotFound()
	api.GetJSON(bookmarkPath(id)).AssertJSON(object{"archive_count": 0})
	api.DeleteJSON(fmt.Sprintf("/api/archives/%d", apiID(archive))).AssertNotFound()
}

func TestDeletingABookmarkRemovesItsArchives(t *testing.T) {
	client, api := newAPI(t)
	id := archivedBookmark(api)
	archive := uploadArchive(api, id, "extension")
	file := dataFile(client, "archives", storedArchive(t, client, archive).FileName)
	if _, err := os.Stat(file); err != nil {
		t.Fatalf("the archive's file is not stored: %v", err)
	}

	api.DeleteJSON(bookmarkPath(id)).AssertNoContent()

	if _, err := os.Stat(file); !os.IsNotExist(err) {
		t.Errorf("the archive's file is still there: %v", err)
	}
	client.AssertDatabaseCount("archives", 0)
	client.AssertDatabaseCount("bookmarks", 0)
}

func TestAMissingFileIsNotFound(t *testing.T) {
	client, api := newAPI(t)
	id := archivedBookmark(api)
	archive := uploadArchive(api, id, "extension")
	if err := os.Remove(dataFile(client, "archives", storedArchive(t, client, archive).FileName)); err != nil {
		t.Fatal(err)
	}

	client.Get(archive["view_url"].(string)).AssertNotFound()
	client.Get("/archives/999").AssertNotFound()
	client.Get("/archives/abc").AssertNotFound()
}
