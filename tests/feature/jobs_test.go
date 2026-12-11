package feature_test

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"go.laravel.com/httpclienttest"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/queuetest"

	"app/actions"
	"app/jobs"
	"app/models"
	"app/services"
	"app/services/archivefiles"
	"app/services/search"
	"app/tests"
)

const fetchedHead = `<html><head><title>Fetched title</title>
<meta name="description" content="Fetched description">
<meta property="og:image" content="https://img.example.net/cover.png"></head><body></body></html>`

const sharedHead = `<html><head><meta property="og:image" content="https://img.example.net/shared.png"></head></html>`

func pngImage(extra ...byte) httpclienttest.Response {
	return httpclienttest.Text("\x89PNG"+string(extra)).WithHeader("Content-Type", "image/png")
}

func titledBookmark(t *testing.T, client *laraveltest.Client, url, title string) models.Bookmark {
	t.Helper()

	return mustSave(t, client, url, actions.BookmarkChanges{Title: &title})
}

func articlePage(t *testing.T) []byte {
	t.Helper()

	contents, err := os.ReadFile("testdata/article.html")
	if err != nil {
		t.Fatal(err)
	}

	return contents
}

func addedArchive(t *testing.T, client *laraveltest.Client, bookmark models.Bookmark, archive archivefiles.NewArchive) models.Archive {
	t.Helper()

	added, err := actions.AddArchive(client.Context(), &bookmark, archive)
	if err != nil {
		t.Fatal(err)
	}

	return added
}

func extensionArchive(t *testing.T, client *laraveltest.Client, bookmark models.Bookmark, contents []byte) models.Archive {
	t.Helper()

	return addedArchive(t, client, bookmark, archivefiles.NewArchive{
		Source:      models.SourceExtension,
		ContentType: "text/html",
		DisplayName: "page.html",
		Contents:    contents,
	})
}

func countFound(t *testing.T, client *laraveltest.Client, text string) int {
	t.Helper()

	expr, err := search.Parse(text)
	if err != nil {
		t.Fatal(err)
	}
	count, err := search.Search{Expr: expr, Sort: models.AddedDesc}.Count(client.Context())
	if err != nil {
		t.Fatal(err)
	}

	return count
}

func readerTextOf(t *testing.T, client *laraveltest.Client, bookmarkID int64) models.ReaderText {
	t.Helper()

	text, err := model.Query[models.ReaderText]().WhereEq("bookmark_id", bookmarkID).First(client.Context())
	if err != nil {
		t.Fatal(err)
	}

	return text
}

func onDisk(path string) bool {
	_, err := os.Stat(path)

	return err == nil
}

func TestMetadataFillsWhatIsEmptyAndDownloadsTheImages(t *testing.T) {
	client := tests.New(t)
	httpclienttest.New(client).
		Respond("meta.example.com/*", httpclienttest.Text(fetchedHead)).
		Respond("gstatic.com/*", pngImage()).
		Respond("img.example.net/cover.png", pngImage(1))
	saved := titledBookmark(t, client, "https://meta.example.com/post", "")
	client.Travel(time.Hour)

	client.Attempt(jobs.FetchMetadata{BookmarkID: saved.ID}).AssertSucceeded()

	bookmark := mustFind(t, client, saved.ID)
	if bookmark.Title != "Fetched title" || bookmark.Description != "Fetched description" {
		t.Errorf("got title %q, description %q", bookmark.Title, bookmark.Description)
	}
	if !bookmark.UpdatedAt.Equal(saved.UpdatedAt) {
		t.Errorf("a job is not an edit: updated at %v, was %v", bookmark.UpdatedAt, saved.UpdatedAt)
	}
	if bookmark.FaviconFile == nil || *bookmark.FaviconFile != "meta.example.com.png" {
		t.Errorf("the favicon file is %v", bookmark.FaviconFile)
	}
	if bookmark.PreviewFile == nil {
		t.Fatal("the bookmark has no preview file")
	}
	preview := *bookmark.PreviewFile
	if !strings.HasSuffix(preview, ".png") || len(preview) != 64+4 {
		t.Errorf("the preview file is %q", preview)
	}
	data := services.From(client.Context()).Bookmarks
	if !onDisk(filepath.Join(data.FaviconsDir(), "meta.example.com.png")) {
		t.Error("the favicon was not written")
	}
	if !onDisk(filepath.Join(data.PreviewsDir(), preview)) {
		t.Error("the preview was not written")
	}
	if count := countFound(t, client, "fetched"); count != 1 {
		t.Errorf("searching the fetched title found %d bookmarks, want 1", count)
	}

	client.Get("/favicons/meta.example.com.png").AssertOK()
}

func TestMetadataKeepsWhatTheUserWrote(t *testing.T) {
	client := tests.New(t)
	httpclienttest.New(client).
		Respond("keep.example.com/*", httpclienttest.Text(fetchedHead)).
		Respond("*", httpclienttest.Status(404))
	saved := titledBookmark(t, client, "https://keep.example.com/post", "My title")

	client.Attempt(jobs.FetchMetadata{BookmarkID: saved.ID}).AssertSucceeded()

	bookmark := mustFind(t, client, saved.ID)
	if bookmark.Title != "My title" || bookmark.Description != "Fetched description" {
		t.Errorf("got title %q, description %q", bookmark.Title, bookmark.Description)
	}
	if bookmark.FaviconFile != nil || bookmark.PreviewFile != nil {
		t.Errorf("got favicon %v, preview %v, want neither", bookmark.FaviconFile, bookmark.PreviewFile)
	}
}

func TestMetadataForAnAddressInsideTheNetworkFailsForGood(t *testing.T) {
	client := tests.New(t)
	sent := httpclienttest.New(client)
	saved := titledBookmark(t, client, "http://192.168.1.10/admin", "Router")

	result := client.Attempt(jobs.FetchMetadata{BookmarkID: saved.ID}).AssertFailed()

	if result.Retryable {
		t.Error("the job would be tried again")
	}
	sent.AssertNothingSent()
	if title := mustFind(t, client, saved.ID).Title; title != "Router" {
		t.Errorf("the title is %q", title)
	}
}

func TestJobsForADeletedBookmarkDoNothing(t *testing.T) {
	client := tests.New(t)
	sent := httpclienttest.New(client)

	client.Attempt(jobs.FetchMetadata{BookmarkID: 999}).AssertSucceeded()
	client.Attempt(jobs.CapturePage{BookmarkID: 999}).AssertSucceeded()
	client.Attempt(jobs.ExtractReaderText{BookmarkID: 999}).AssertSucceeded()
	client.Attempt(jobs.SaveToWayback{BookmarkID: 999}).AssertSucceeded()

	sent.AssertNothingSent()
	client.AssertDatabaseEmpty("reader_texts")
}

func TestACaptureBecomesAServerArchive(t *testing.T) {
	client := tests.New(t)
	httpclienttest.New(client).Respond("cap.example.com/*", httpclienttest.
		Text("<html><head><title>T</title></head><body><p>Captured body</p></body></html>").
		WithHeader("Content-Type", "text/html"))
	saved := titledBookmark(t, client, "https://cap.example.com/page", "Page")
	queued := queuetest.New(client)

	client.Attempt(jobs.CapturePage{BookmarkID: saved.ID}).AssertSucceeded()

	archive, err := model.Query[models.Archive]().First(client.Context())
	if err != nil {
		t.Fatal(err)
	}
	if archive.BookmarkID != saved.ID || archive.Source != models.SourceServer {
		t.Errorf("the archive is of bookmark %d, from %s", archive.BookmarkID, archive.Source)
	}
	if archive.ContentType != "text/html" || archive.DisplayName != "Basic capture" {
		t.Errorf("the archive is %q, named %q", archive.ContentType, archive.DisplayName)
	}
	queued.AssertPushed(func(job queuetest.Job[jobs.ExtractReaderText]) bool {
		return job.Job.BookmarkID == saved.ID
	})
	contents, found, err := archivefiles.Read(client.Context(), archive.FileName)
	if err != nil {
		t.Fatal(err)
	}
	if !found || !strings.Contains(string(contents), "Captured body") {
		t.Errorf("the archive file holds %q", contents)
	}
	client.Get(fmt.Sprintf("/archives/%d", archive.ID)).AssertOK().AssertSee("Captured body")

	detailed, err := model.Query[models.Bookmark]().Scope(models.Detailed).Find(client.Context(), saved.ID)
	if err != nil {
		t.Fatal(err)
	}
	if !detailed.HasOnlyBasicCaptures() {
		t.Error("the bookmark has more than basic captures")
	}
	if !detailed.UpdatedAt.Equal(saved.UpdatedAt) {
		t.Errorf("a job is not an edit: updated at %v, was %v", detailed.UpdatedAt, saved.UpdatedAt)
	}
}

func TestAPageThatIsGoneIsNotCapturedAgain(t *testing.T) {
	client := tests.New(t)
	httpclienttest.New(client).Respond("gone.example.com/*", httpclienttest.Status(404))
	saved := titledBookmark(t, client, "https://gone.example.com/page", "Page")

	result := client.Attempt(jobs.CapturePage{BookmarkID: saved.ID}).AssertFailed()

	if result.Retryable {
		t.Error("the job would be tried again")
	}
	client.AssertDatabaseCount("archives", 0)
}

func TestReaderTextIsExtractedStoredAndSearchable(t *testing.T) {
	client := tests.New(t)
	saved := titledBookmark(t, client, "https://example.com/post", "Post")
	archive := extensionArchive(t, client, saved, articlePage(t))
	if count := countFound(t, client, "searchable memory"); count != 0 {
		t.Fatalf("the article is found before its text is extracted: %d", count)
	}
	client.Travel(time.Hour)

	client.Attempt(jobs.ExtractReaderText{BookmarkID: saved.ID}).AssertSucceeded()

	text := readerTextOf(t, client, saved.ID)
	if text.Status != models.ReaderOK || text.Error != "" {
		t.Errorf("the status is %s, error %q", text.Status, text.Error)
	}
	if text.ArchiveID == nil || *text.ArchiveID != archive.ID {
		t.Errorf("extracted from archive %v, want %d", text.ArchiveID, archive.ID)
	}
	if !strings.Contains(text.Markdown, "## Why readable text matters") {
		t.Errorf("the markdown is:\n%s", text.Markdown)
	}
	if text.WordCount <= 300 {
		t.Errorf("counted %d words, want over 300", text.WordCount)
	}
	if !text.ExtractedAt.Equal(client.Now()) {
		t.Errorf("extracted at %v, want %v", text.ExtractedAt, client.Now())
	}
	bookmark := mustFind(t, client, saved.ID)
	if bookmark.ReaderStatus != models.ReaderOK {
		t.Errorf("the bookmark's reader status is %s", bookmark.ReaderStatus)
	}
	if !bookmark.UpdatedAt.Equal(saved.UpdatedAt) {
		t.Errorf("a job is not an edit: updated at %v, was %v", bookmark.UpdatedAt, saved.UpdatedAt)
	}
	if count := countFound(t, client, `"searchable memory"`); count != 1 {
		t.Errorf("searching the reader text found %d bookmarks, want 1", count)
	}

	// Extracting again replaces the row.
	client.Attempt(jobs.ExtractReaderText{BookmarkID: saved.ID}).AssertSucceeded()
	client.AssertDatabaseCount("reader_texts", 1)
}

func TestUnreadableArchivesAreRecordedAsFailed(t *testing.T) {
	client := tests.New(t)
	saved := titledBookmark(t, client, "https://example.com/post", "Post")
	extensionArchive(t, client, saved, []byte(`<html><body><nav><a href="/">Home</a></nav></body></html>`))

	client.Attempt(jobs.ExtractReaderText{BookmarkID: saved.ID}).AssertSucceeded()

	text := readerTextOf(t, client, saved.ID)
	if text.Status != models.ReaderFailed || text.Error != "no readable content" {
		t.Errorf("the status is %s, error %q", text.Status, text.Error)
	}
	if status := mustFind(t, client, saved.ID).ReaderStatus; status != models.ReaderFailed {
		t.Errorf("the bookmark's reader status is %s", status)
	}
}

func TestABookmarkWithNothingReadableHasNoReaderText(t *testing.T) {
	client := tests.New(t)
	saved := titledBookmark(t, client, "https://example.com/post", "Post")
	addedArchive(t, client, saved, archivefiles.NewArchive{
		Source:      models.SourceUpload,
		ContentType: "image/png",
		DisplayName: "shot.png",
		Contents:    []byte{1, 2, 3},
	})

	client.Attempt(jobs.ExtractReaderText{BookmarkID: saved.ID}).AssertSucceeded()

	text := readerTextOf(t, client, saved.ID)
	if text.Status != models.ReaderNone || text.ArchiveID != nil {
		t.Errorf("the status is %s, of archive %v", text.Status, text.ArchiveID)
	}
}

func TestSavingQueuesTheBackgroundWork(t *testing.T) {
	client := tests.New(t)
	queued := queuetest.New(client)

	created, err := actions.SaveBookmark(client.Context(), "https://example.com/a", actions.BookmarkChanges{})
	if err != nil {
		t.Fatal(err)
	}
	if !created.Created {
		t.Fatal("expected a new bookmark")
	}
	queued.AssertPushed(func(job queuetest.Job[jobs.FetchMetadata]) bool {
		return job.Job.BookmarkID == created.Bookmark.ID
	})
	queued.AssertPushed(func(job queuetest.Job[jobs.CapturePage]) bool {
		return job.Job.BookmarkID == created.Bookmark.ID
	})
	queued.AssertNotPushed[jobs.SaveToWayback]()

	// An existing bookmark without an archive is captured, but its metadata is not fetched again.
	mustSave(t, client, "https://example.com/a", actions.BookmarkChanges{})
	queued.AssertPushedTimes[jobs.FetchMetadata](1)
	queued.AssertPushedTimes[jobs.CapturePage](2)

	_, err = actions.SaveBookmarkWith(client.Context(), "https://example.com/b", actions.BookmarkChanges{}, actions.CaptureNothing)
	if err != nil {
		t.Fatal(err)
	}
	queued.AssertPushedTimes[jobs.FetchMetadata](2)
	queued.AssertPushedTimes[jobs.CapturePage](2)
}

func TestANewBookmarkIsSavedToWaybackWhenTheSettingsSaySo(t *testing.T) {
	client := tests.New(t)
	queued := queuetest.New(client)
	if _, err := actions.UpdateSettings(client.Context(), actions.SettingsChanges{WaybackEnabled: new(true)}); err != nil {
		t.Fatal(err)
	}

	created := mustSave(t, client, "https://example.com/a", actions.BookmarkChanges{})
	mustSave(t, client, "https://example.com/a", actions.BookmarkChanges{})

	queued.AssertPushedTimes[jobs.SaveToWayback](1)
	queued.AssertPushed(func(job queuetest.Job[jobs.SaveToWayback]) bool {
		return job.Job.BookmarkID == created.ID
	})
}

func TestAnArchivedBookmarkIsNotCapturedOnSave(t *testing.T) {
	client := tests.New(t)
	saved := titledBookmark(t, client, "https://example.com/a", "A")
	queued := queuetest.New(client)

	extensionArchive(t, client, saved, articlePage(t))
	queued.AssertPushed(func(job queuetest.Job[jobs.ExtractReaderText]) bool {
		return job.Job.BookmarkID == saved.ID
	})

	mustSave(t, client, "https://example.com/a", actions.BookmarkChanges{})
	queued.AssertNotPushed[jobs.CapturePage]()
}

func TestAReplacedPreviewIsDeletedWithItsLastUser(t *testing.T) {
	client := tests.New(t)
	httpclienttest.New(client).
		Respond("one.example.com/*", httpclienttest.Text(sharedHead)).
		Respond("two.example.com/*", httpclienttest.Text(sharedHead)).
		Respond("img.example.net/shared.png", pngImage()).
		Respond("*", httpclienttest.Status(404))
	one := titledBookmark(t, client, "https://one.example.com/", "")
	two := titledBookmark(t, client, "https://two.example.com/", "")
	client.Attempt(jobs.FetchMetadata{BookmarkID: one.ID}).AssertSucceeded()
	client.Attempt(jobs.FetchMetadata{BookmarkID: two.ID}).AssertSucceeded()
	preview := mustFind(t, client, one.ID).PreviewFile
	if preview == nil {
		t.Fatal("the bookmark has no preview")
	}
	file := filepath.Join(services.From(client.Context()).Bookmarks.PreviewsDir(), *preview)
	if !onDisk(file) {
		t.Fatal("the preview was not written")
	}

	if err := actions.DeleteBookmark(client.Context(), mustFind(t, client, one.ID)); err != nil {
		t.Fatal(err)
	}
	if !onDisk(file) {
		t.Error("the preview is gone while the other bookmark still uses it")
	}

	if err := actions.DeleteBookmark(client.Context(), mustFind(t, client, two.ID)); err != nil {
		t.Fatal(err)
	}
	if onDisk(file) {
		t.Error("the preview outlived its last user")
	}
}

func TestMetadataLeavesTheImagesThatAreTurnedOff(t *testing.T) {
	client := tests.New(t)
	httpclienttest.New(client).Respond("quiet.example.com/*", httpclienttest.Text(fetchedHead))
	_, err := actions.UpdateSettings(client.Context(), actions.SettingsChanges{
		FaviconsEnabled: new(false),
		PreviewsEnabled: new(false),
	})
	if err != nil {
		t.Fatal(err)
	}
	saved := titledBookmark(t, client, "https://quiet.example.com/post", "")

	client.Attempt(jobs.FetchMetadata{BookmarkID: saved.ID}).AssertSucceeded()

	bookmark := mustFind(t, client, saved.ID)
	if bookmark.Title != "Fetched title" {
		t.Errorf("the title is %q", bookmark.Title)
	}
	if bookmark.FaviconFile != nil || bookmark.PreviewFile != nil {
		t.Errorf("got favicon %v, preview %v, want neither", bookmark.FaviconFile, bookmark.PreviewFile)
	}
}

func TestTheWaybackSnapshotIsRemembered(t *testing.T) {
	client := tests.New(t)
	httpclienttest.New(client).Respond("web.archive.org/save/*", httpclienttest.Text("saved"))
	saved := titledBookmark(t, client, "https://example.com/kept", "Kept")
	client.Travel(time.Hour)

	client.Attempt(jobs.SaveToWayback{BookmarkID: saved.ID}).AssertSucceeded()

	bookmark := mustFind(t, client, saved.ID)
	if bookmark.WebArchiveURL == nil {
		t.Fatal("the bookmark has no snapshot URL")
	}
	want := "https://web.archive.org/web/" + saved.CreatedAt.Format("20060102150405") + "/https://example.com/kept"
	if *bookmark.WebArchiveURL != want {
		t.Errorf("the snapshot is %q, want %q", *bookmark.WebArchiveURL, want)
	}
	if !bookmark.UpdatedAt.Equal(saved.UpdatedAt) {
		t.Errorf("a job is not an edit: updated at %v, was %v", bookmark.UpdatedAt, saved.UpdatedAt)
	}
}

func TestAWaybackSaveThatIsRefusedIsTriedAgain(t *testing.T) {
	client := tests.New(t)
	httpclienttest.New(client).Respond("web.archive.org/save/*", httpclienttest.Status(429))
	saved := titledBookmark(t, client, "https://example.com/busy", "Busy")

	result := client.Attempt(jobs.SaveToWayback{BookmarkID: saved.ID}).AssertFailed()

	if !result.Retryable {
		t.Error("the job would not be tried again")
	}
	if snapshot := mustFind(t, client, saved.ID).WebArchiveURL; snapshot != nil {
		t.Errorf("the snapshot is %q", *snapshot)
	}
}
