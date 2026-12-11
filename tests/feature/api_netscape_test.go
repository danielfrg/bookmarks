package feature_test

import (
	"strings"
	"testing"
	"time"

	"go.laravel.com/laraveltest"
	"go.laravel.com/queuetest"
	"go.laravel.com/webtest"

	"app/jobs"
)

const netscapeFile = `<!DOCTYPE NETSCAPE-Bookmark-file-1>
<DL><p>
<DT><A HREF="https://example.com/a" ADD_DATE="1700000000" LAST_MODIFIED="1700000500" TOREAD="1" TAGS="rust,web">First</A>
<DD>About the first[bookmarks-notes]My notes[/bookmarks-notes]
<DT><A HREF="https://example.com/b">Second</A>
<DT><A HREF="javascript:alert(1)">A bookmarklet</A>
<DT><A HREF="not a url">Broken</A>
</DL><p>
`

func importNetscape(api *laraveltest.Client, contents string) *webtest.Response {
	return api.Upload("/api/import/netscape", nil, webtest.File{
		Field:   "file",
		Name:    "bookmarks.html",
		Content: []byte(contents),
	})
}

func TestAnImportCreatesBookmarksAndSkipsWhatIsNotOne(t *testing.T) {
	client, api := newAPI(t)
	queued := queuetest.New(client)

	importNetscape(api, netscapeFile).
		AssertOK().
		AssertExactJSON(object{"created": 2, "updated": 0, "skipped": 2})

	api.GetJSON("/api/bookmarks?sort=added_asc").AssertJSON(object{
		"count": 2,
		"results": []any{
			object{
				"url":           "https://example.com/a",
				"title":         "First",
				"description":   "About the first",
				"notes":         "My notes",
				"tags":          []string{"rust", "web"},
				"unread":        true,
				"date_added":    "2023-11-14T22:13:20Z",
				"date_modified": "2023-11-14T22:21:40Z",
			},
			object{"url": "https://example.com/b", "title": "Second", "tags": []string{}, "unread": false},
		},
	})
	api.GetJSON("/api/bookmarks?q=notes").AssertJSON(object{"count": 1})

	queued.AssertPushedTimes[jobs.FetchMetadata](2)
	queued.AssertNotPushed[jobs.CapturePage]()
}

func TestImportingOverABookmarkAddsToIt(t *testing.T) {
	client, api := newAPI(t)
	before := apiSave(api, object{
		"url":         "https://example.com/a",
		"title":       "Mine",
		"description": "Kept",
		"notes":       "Kept notes",
		"tags":        []string{"mine"},
		"unread":      true,
	})
	client.Travel(time.Hour)

	again := `<DL><DT><A HREF="https://example.com/a/" ADD_DATE="1700000000" TOREAD="0" TAGS="web"></A></DL>`
	importNetscape(api, again).
		AssertExactJSON(object{"created": 0, "updated": 1, "skipped": 0})

	api.GetJSON(bookmarkPath(apiID(before))).AssertJSON(object{
		"title":       "Mine",
		"description": "Kept",
		"notes":       "Kept notes",
		"tags":        []string{"mine", "web"},
		"unread":      true,
		"date_added":  before["date_added"],
	})
}

func TestAnImportNeedsAFile(t *testing.T) {
	_, api := newAPI(t)

	api.Upload("/api/import/netscape", nil).
		AssertUnprocessable().
		AssertInvalid("file")

	importNetscape(api, "<p>Nothing here</p>").
		AssertExactJSON(object{"created": 0, "updated": 0, "skipped": 0})
}

func TestAnExportCanBeImportedAgain(t *testing.T) {
	client, api := newAPI(t)
	api.PostJSON("/api/bookmarks?capture=none", object{
		"url":         "https://example.com/a?x=1&y=2",
		"title":       "Tom & <Jerry>",
		"description": `A "description"`,
		"notes":       "Line one\nLine <two>",
		"tags":        []string{"rust", "web"},
		"unread":      true,
	}).AssertCreated()
	client.Travel(time.Minute)
	api.PostJSON("/api/bookmarks?capture=none", object{"url": "https://example.com/untitled"}).AssertCreated()
	before := api.GetJSON("/api/bookmarks?sort=added_asc").JSON[object]()["results"].([]any)

	export := api.Get("/api/export/netscape").
		AssertOK().
		AssertHeader("Content-Disposition", `attachment; filename="bookmarks.html"`)
	html := export.Body
	if !strings.HasPrefix(html, "<!DOCTYPE NETSCAPE-Bookmark-file-1>") {
		t.Errorf("the export does not start with the doctype:\n%s", html)
	}
	for _, expected := range []string{">Tom &amp; &lt;Jerry&gt;</A>", ">https://example.com/untitled</A>"} {
		if !strings.Contains(html, expected) {
			t.Errorf("the export does not have %s:\n%s", expected, html)
		}
	}

	for _, bookmark := range before {
		api.DeleteJSON(bookmarkPath(apiID(bookmark.(object)))).AssertNoContent()
	}
	importNetscape(api, html).
		AssertExactJSON(object{"created": 2, "updated": 0, "skipped": 0})

	after := api.GetJSON("/api/bookmarks?sort=added_asc").JSON[object]()["results"].([]any)
	for i := range before {
		was, is := before[i].(object), after[i].(object)
		api.GetJSON(bookmarkPath(apiID(is))).AssertJSON(object{
			"url":         was["url"],
			"description": was["description"],
			"notes":       was["notes"],
			"tags":        was["tags"],
			"unread":      was["unread"],
		})
		// The format keeps dates to the second.
		for _, field := range []string{"date_added", "date_modified"} {
			if was[field].(string)[:19] != is[field].(string)[:19] {
				t.Errorf("%s was %v and is %v", field, was[field], is[field])
			}
		}
	}
	assertEqual(t, "the first title", after[0].(object)["title"].(string), "Tom & <Jerry>")
	// An empty title is exported as the URL, so that is what comes back.
	assertEqual(t, "the second title", after[1].(object)["title"].(string), "https://example.com/untitled")
}
