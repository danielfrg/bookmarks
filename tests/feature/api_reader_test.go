package feature_test

import (
	"fmt"
	"os"
	"strings"
	"testing"
	"unicode/utf8"

	"go.laravel.com/laraveltest"
	"go.laravel.com/queuetest"
	"go.laravel.com/webtest"

	"app/jobs"
)

func articleArchive(t *testing.T) webtest.File {
	t.Helper()

	article, err := os.ReadFile("testdata/article.html")
	if err != nil {
		t.Fatal(err)
	}

	return webtest.File{Field: "file", Name: "article.html", Content: article}
}

func readerBookmark(api *laraveltest.Client) int64 {
	return apiID(apiSave(api, object{"url": "https://example.com/post", "title": "Post"}))
}

func bookmarkJob[T any](id int64, bookmarkID func(T) int64) func(queuetest.Job[T]) bool {
	return func(job queuetest.Job[T]) bool {
		return bookmarkID(job.Job) == id
	}
}

func TestSavingThroughTheAPIQueuesTheWorkItAsksFor(t *testing.T) {
	client, api := newAPI(t)
	queued := queuetest.New(client)

	api.PostJSON("/api/bookmarks", object{"url": "https://example.com/a"}).AssertCreated()
	queued.AssertPushedTimes[jobs.FetchMetadata](1)
	queued.AssertPushedTimes[jobs.CapturePage](1)

	api.PostJSON("/api/bookmarks?capture=none", object{"url": "https://example.com/b"}).AssertCreated()
	queued.AssertPushedTimes[jobs.FetchMetadata](2)
	queued.AssertPushedTimes[jobs.CapturePage](1)
}

func TestCaptureAndExtractionAreRequestedAndRunLater(t *testing.T) {
	client, api := newAPI(t)
	id := readerBookmark(api)
	queued := queuetest.New(client)

	api.PostJSON(fmt.Sprintf("/api/bookmarks/%d/capture", id), nil).AssertStatus(202)
	queued.AssertPushed(bookmarkJob(id, func(job jobs.CapturePage) int64 { return job.Bookmark.ID }))

	api.PostJSON(fmt.Sprintf("/api/bookmarks/%d/reader/extract", id), nil).AssertStatus(202)
	queued.AssertPushed(bookmarkJob(id, func(job jobs.ExtractReaderText) int64 { return job.Bookmark.ID }))

	api.PostJSON("/api/bookmarks/999/capture", nil).AssertNotFound()
	api.PostJSON("/api/bookmarks/999/reader/extract", nil).AssertNotFound()
	client.PostJSON(fmt.Sprintf("/api/bookmarks/%d/capture", id), nil).AssertUnauthorized()
}

func TestReaderTextIsReadInPages(t *testing.T) {
	client, api := newAPI(t)
	id := readerBookmark(api)
	path := fmt.Sprintf("/api/bookmarks/%d/reader", id)

	api.GetJSON(path).AssertOK().AssertExactJSON(object{
		"status":       "none",
		"error":        "",
		"markdown":     "",
		"offset":       0,
		"total_chars":  0,
		"next_offset":  nil,
		"word_count":   0,
		"extracted_at": nil,
	})
	api.GetJSON(bookmarkPath(id)).AssertJSON(object{"reader_status": "none"})

	api.Upload(archivesPath(id), nil, articleArchive(t)).AssertCreated()
	client.Attempt(jobs.ExtractReaderText{Bookmark: mustFind(t, client, id)}).AssertSucceeded()

	api.GetJSON(bookmarkPath(id)).AssertJSON(object{"reader_status": "ok"})
	whole := api.GetJSON(path).AssertOK().JSON[object]()
	assertEqual(t, "the status", whole["status"].(string), "ok")
	if whole["next_offset"] != nil {
		t.Errorf("the whole text has a next offset: %v", whole["next_offset"])
	}
	if _, ok := whole["extracted_at"].(string); !ok {
		t.Errorf("extracted_at is %v", whole["extracted_at"])
	}
	total := int(whole["total_chars"].(float64))
	assertEqual(t, "the length of the text", utf8.RuneCountInString(whole["markdown"].(string)), total)

	// Read it in pages, as an agent does, and get the same text back.
	offset := 0
	var joined strings.Builder
	for {
		page := api.GetJSON(fmt.Sprintf("%s?offset=%d&max_chars=600", path, offset)).AssertOK().JSON[object]()
		markdown := page["markdown"].(string)
		if utf8.RuneCountInString(markdown) > 600 {
			t.Fatalf("the page at %d is longer than asked for", offset)
		}
		joined.WriteString(markdown)

		next, more := page["next_offset"].(float64)
		if !more {
			break
		}
		if !strings.HasSuffix(markdown, "\n\n") {
			t.Errorf("the page at %d does not end at a paragraph break", offset)
		}
		offset = int(next)
	}
	assertEqual(t, "the pages together", joined.String(), whole["markdown"].(string))

	api.GetJSON(fmt.Sprintf("%s?offset=%d", path, total+1)).
		AssertUnprocessable().
		AssertJSONStructure(object{"errors": object{"offset": []any{}}})
	api.GetJSON("/api/bookmarks/999/reader").AssertNotFound()
	assertEqual(t, "bookmarks found by their reader text", apiCount(api, "/api/bookmarks?q=%22searchable%20memory%22"), 1)
}

func TestBulkActionsQueueBackgroundWork(t *testing.T) {
	client, api := newAPI(t)
	id := readerBookmark(api)
	queued := queuetest.New(client)

	for _, action := range []string{"refresh_metadata", "capture", "extract"} {
		api.PostJSON("/api/bookmarks/bulk", object{"ids": []int64{id, 999}, "action": action}).
			AssertOK().
			AssertJSON(object{"affected": 1})
	}

	queued.AssertPushed(bookmarkJob(id, func(job jobs.FetchMetadata) int64 { return job.Bookmark.ID }))
	queued.AssertPushed(bookmarkJob(id, func(job jobs.CapturePage) int64 { return job.Bookmark.ID }))
	queued.AssertPushed(bookmarkJob(id, func(job jobs.ExtractReaderText) int64 { return job.Bookmark.ID }))
}

func TestTheWebUIRequestsTheSameWork(t *testing.T) {
	client, api := newAPI(t)
	id := readerBookmark(api)
	queued := queuetest.New(client)
	list := fmt.Sprintf("/?view=%d", id)

	client.From(list).
		Post(fmt.Sprintf("/bookmarks/%d/capture?view=%d", id, id), nil).
		AssertInertia("Bookmarks/Index").
		AssertProp("viewing.id", id).
		AssertProp("viewing.reader", nil).
		AssertFlash("notice", "Capture queued")
	queued.AssertPushed[jobs.CapturePage]()

	client.From(list).WithoutRedirects().
		Post(fmt.Sprintf("/bookmarks/%d/reader/extract?view=%d", id, id), nil).
		AssertRedirect(list)
	queued.AssertPushed[jobs.ExtractReaderText]()
}

func TestTheReaderPageGetsTheText(t *testing.T) {
	client, api := newAPI(t)
	id := readerBookmark(api)
	api.Upload(archivesPath(id), nil, articleArchive(t)).AssertCreated()
	client.Attempt(jobs.ExtractReaderText{Bookmark: mustFind(t, client, id)}).AssertSucceeded()

	client.Get(fmt.Sprintf("/?read=%d", id)).
		AssertOK().
		AssertInertia("Bookmarks/Index").
		AssertProp("reading.id", id).
		AssertProp("reading.bookmark.id", id).
		AssertProp("reading.status", "ok").
		AssertInertiaMatches(func(props *webtest.JSON) {
			props.
				Where("reading.markdown", func(markdown string) bool {
					return strings.Contains(markdown, "## Why readable text matters")
				}).
				Where("reading.word_count", func(words int) bool { return words > 300 }).
				Etc()
		})
	client.Get(fmt.Sprintf("/?view=%d", id)).
		AssertInertia("Bookmarks/Index").
		AssertProp("viewing.reader.status", "ok").
		AssertPropMissing("viewing.reader.markdown").
		AssertProp("reading", nil)
	client.Get("/?read=999").
		AssertOK().
		AssertInertia("Bookmarks/Index").
		AssertProp("reading.bookmark", nil).
		AssertProp("reading.status", "none")
}
