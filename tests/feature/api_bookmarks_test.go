package feature_test

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"go.laravel.com/httpclienttest"

	"app/database/factories"
	"app/models"
	"app/services/search"
)

func TestSavingCreatesThenMerges(t *testing.T) {
	client, api := newAPI(t)

	api.PostJSON("/api/bookmarks?capture=none", object{"url": "https://example.com/a", "title": "One", "tags": []string{"Go", "web"}}).
		AssertCreated().
		AssertJSON(object{"title": "One", "tags": []string{"go", "web"}, "reader_status": "none"})

	api.PostJSON("/api/bookmarks?capture=none", object{"url": "https://example.com/a", "title": "Two"}).
		AssertOK().
		AssertJSON(object{"title": "Two", "tags": []string{"go", "web"}})

	client.AssertDatabaseCount("bookmarks", 1)
}

func TestABookmarkHasTheFullShape(t *testing.T) {
	_, api := newAPI(t)

	res := api.PostJSON("/api/bookmarks?capture=none", object{"url": "https://example.com/a"})

	assertKeys(t, res,
		"id",
		"url",
		"title",
		"description",
		"notes",
		"tags",
		"unread",
		"favicon_url",
		"preview_image_url",
		"web_archive_url",
		"date_added",
		"date_modified",
		"archive_count",
		"basic_capture_only",
		"latest_archive_url",
		"reader_status",
	)
	res.AssertExactJSON(object{
		"id":                 apiID(res.JSON[object]()),
		"url":                "https://example.com/a",
		"title":              "",
		"description":        "",
		"notes":              "",
		"tags":               []string{},
		"unread":             false,
		"favicon_url":        "",
		"preview_image_url":  "",
		"web_archive_url":    "",
		"date_added":         res.JSON[object]()["date_added"],
		"date_modified":      res.JSON[object]()["date_added"],
		"archive_count":      0,
		"basic_capture_only": false,
		"latest_archive_url": "",
		"reader_status":      "none",
	})
	if added := res.JSON[object]()["date_added"].(string); !strings.HasSuffix(added, "Z") {
		t.Errorf("the date %s is not in UTC", added)
	}
}

func TestFileNamesBecomeURLs(t *testing.T) {
	client, api := newAPI(t)
	bookmark := client.Create(factories.Bookmark, func(bookmark *models.Bookmark) {
		bookmark.FaviconFile = new("f.png")
		bookmark.PreviewFile = new("p.jpg")
		bookmark.WebArchiveURL = new("https://web.archive.org/web/2026/https://example.com")
	})

	api.GetJSON(bookmarkPath(bookmark.ID)).
		AssertOK().
		AssertJSON(object{
			"favicon_url":       "/favicons/f.png",
			"preview_image_url": "/previews/p.jpg",
			"web_archive_url":   "https://web.archive.org/web/2026/https://example.com",
		})
}

func TestShowPatchAndDelete(t *testing.T) {
	client, api := newAPI(t)
	bookmark := apiSave(api, object{"url": "https://example.com/a", "title": "T"})
	path := bookmarkPath(apiID(bookmark))

	api.GetJSON(path).AssertOK().AssertJSON(object{"title": "T"})

	api.PatchJSON(path, object{"unread": true, "tags": []string{"x"}}).
		AssertOK().
		AssertJSON(object{"unread": true, "title": "T", "tags": []string{"x"}})

	api.DeleteJSON(path).AssertNoContent()
	api.GetJSON(path).AssertNotFound()
	client.AssertDatabaseCount("bookmarks", 0)
}

func TestPatchClearsTagsWithAnEmptyListAndKeepsThemWhenAbsent(t *testing.T) {
	_, api := newAPI(t)
	bookmark := apiSave(api, object{"url": "https://example.com/a", "tags": []string{"go", "web"}})
	path := bookmarkPath(apiID(bookmark))

	api.PatchJSON(path, object{"title": "New"}).
		AssertJSON(object{"title": "New", "tags": []string{"go", "web"}})

	api.PatchJSON(path, object{"tags": nil}).
		AssertJSON(object{"tags": []string{"go", "web"}})

	api.PatchJSON(path, object{"tags": []string{}}).
		AssertOK().
		AssertJSONCount("tags", 0)
}

func TestEmptyTextClearsAFieldAndAbsentTextKeepsIt(t *testing.T) {
	_, api := newAPI(t)
	bookmark := apiSave(api, object{"url": "https://example.com/a", "title": "T", "notes": "n", "description": "d"})

	api.PatchJSON(bookmarkPath(apiID(bookmark)), object{"title": "", "notes": nil, "unread": nil}).
		AssertOK().
		AssertJSON(object{"title": "", "notes": "", "description": "d", "unread": false})
}

func TestTagsInOneStringAreSplit(t *testing.T) {
	_, api := newAPI(t)

	api.PostJSON("/api/bookmarks", object{"url": "https://example.com/a", "tags": []string{"Go, web", " rust\tGO "}}).
		AssertCreated().
		AssertJSON(object{"tags": []string{"go", "rust", "web"}})
}

func TestInvalidURLsAreRejected(t *testing.T) {
	client, api := newAPI(t)
	tooLong := "https://x.com/" + strings.Repeat("a", 2049-len("https://x.com/"))

	for _, url := range []string{"ftp://x", "not a url", "", "   ", "https://", "javascript:alert(1)", tooLong} {
		api.PostJSON("/api/bookmarks", object{"url": url}).
			AssertUnprocessable().
			AssertJSONStructure(object{"message": []any{}, "errors": object{"url": []any{}}})
	}
	api.PostJSON("/api/bookmarks", object{}).AssertUnprocessable()

	client.AssertDatabaseCount("bookmarks", 0)
}

func TestValidURLsAreAcceptedAndTrimmed(t *testing.T) {
	_, api := newAPI(t)
	longest := "https://x.com/" + strings.Repeat("a", 2048-len("https://x.com/"))

	api.PostJSON("/api/bookmarks", object{"url": "  HTTP://x.com/a?b=1#c  "}).
		AssertCreated().
		AssertJSON(object{"url": "HTTP://x.com/a?b=1#c"})
	api.PostJSON("/api/bookmarks", object{"url": longest}).AssertCreated()

	// What a browser has in its address bar is not always a strictly valid URL.
	for _, url := range []string{"https://my_host.example.com/", "https://example.com/?q=a|b", "https://example.com/100%"} {
		api.PostJSON("/api/bookmarks", object{"url": url}).AssertCreated().AssertJSON(object{"url": url})
	}
}

func TestPatchingTheURL(t *testing.T) {
	_, api := newAPI(t)
	a := apiSave(api, object{"url": "https://example.com/a"})
	b := apiSave(api, object{"url": "https://example.com/b"})

	api.PatchJSON(bookmarkPath(apiID(b)), object{"url": "https://Example.com/a/"}).
		AssertConflict().
		AssertJSON(object{"message": "A bookmark with this URL already exists."})

	api.PatchJSON(bookmarkPath(apiID(b)), object{"url": "nope"}).AssertUnprocessable()

	api.PatchJSON(bookmarkPath(apiID(a)), object{"url": "", "title": "kept url"}).
		AssertOK().
		AssertJSON(object{"url": "https://example.com/a", "title": "kept url"})

	api.PatchJSON(bookmarkPath(apiID(a)), object{"url": "https://example.com/c"}).
		AssertOK().
		AssertJSON(object{"url": "https://example.com/c"})
}

func TestMissingBookmarksAreNotFound(t *testing.T) {
	_, api := newAPI(t)

	for _, path := range []string{"/api/bookmarks/9999", "/api/bookmarks/abc"} {
		api.GetJSON(path).AssertNotFound()
		api.PatchJSON(path, object{"title": "x"}).AssertNotFound()
		api.DeleteJSON(path).AssertNotFound()
	}
}

func TestUnknownFieldsAreIgnored(t *testing.T) {
	_, api := newAPI(t)
	bookmark := api.PostJSON("/api/bookmarks?capture=none", object{"url": "https://example.com/x", "future_field": 1}).
		AssertCreated().
		JSON[object]()

	api.PatchJSON(bookmarkPath(apiID(bookmark)), object{"title": "n", "future_field": []int{1}}).AssertOK()
}

func TestInvalidSaveOptionsFallBackToTheDefault(t *testing.T) {
	_, api := newAPI(t)

	api.PostJSON("/api/bookmarks?capture=bogus", object{"url": "https://example.com/z"}).AssertCreated()
}

func TestTheListIsPagedAndCounted(t *testing.T) {
	client, api := newAPI(t)
	client.CreateMany(2, factories.Bookmark)

	api.GetJSON("/api/bookmarks?limit=1").
		AssertOK().
		AssertJSONPath("count", 2).
		AssertJSONCount("results", 1).
		AssertJSONPath("results.0.snippet", "").
		AssertJSONPath("results.0.tags", []string{})

	api.GetJSON("/api/bookmarks?limit=0").AssertJSONCount("results", 2)
	api.GetJSON("/api/bookmarks?limit=9999").AssertJSONCount("results", 2)
	api.GetJSON("/api/bookmarks?limit=-1").AssertJSONCount("results", 2)
	api.GetJSON("/api/bookmarks?offset=1").AssertJSONCount("results", 1)

	api.GetJSON("/api/bookmarks?offset=5").
		AssertOK().
		AssertJSONPath("count", 2).
		AssertJSONPath("results", []any{})
}

func TestTheListIsCappedAt500(t *testing.T) {
	client, api := newAPI(t)
	client.InsertMany(501, factories.Bookmark)

	api.GetJSON("/api/bookmarks?limit=9999").AssertJSONCount("results", 500)
	api.GetJSON("/api/bookmarks").AssertJSONCount("results", 50)
}

func TestTheListIncludesEachBookmarksTags(t *testing.T) {
	client, api := newAPI(t)
	tags := client.CreateMany(2, factories.Tag)
	client.Create(factories.Bookmark.Attach("tags", tags[0], tags[1]))

	names := []string{tags[0].Name, tags[1].Name}
	slices.Sort(names)

	api.GetJSON("/api/bookmarks").
		AssertOK().
		AssertJSON(object{"results": []any{object{"tags": names}}})
}

func TestTheListFiltersByUnread(t *testing.T) {
	client, api := newAPI(t)
	read := client.Create(factories.Bookmark)
	unread := client.Create(factories.Bookmark.State(factories.Unread))

	assertIDs(t, "unread", apiResultIDs(api, "/api/bookmarks?unread=yes"), unread.ID)
	assertIDs(t, "read", apiResultIDs(api, "/api/bookmarks?unread=no"), read.ID)
	assertEqual(t, "the unread count", apiCount(api, "/api/bookmarks?unread=yes"), 1)
	assertEqual(t, "the count with an unknown filter", apiCount(api, "/api/bookmarks?unread=maybe"), 2)
}

func TestTheListSorts(t *testing.T) {
	client, api := newAPI(t)
	titled := func(title string) int64 {
		bookmark := client.Create(factories.Bookmark, func(bookmark *models.Bookmark) { bookmark.Title = title })
		client.Travel(time.Hour)

		return bookmark.ID
	}
	a := titled("banana")
	b := titled("Apple")
	c := titled("cherry")
	api.PatchJSON(bookmarkPath(a), object{"notes": "touched"}).AssertOK()

	cases := []struct {
		query string
		want  []int64
	}{
		{"", []int64{c, b, a}},
		{"?sort=added_desc", []int64{c, b, a}},
		{"?sort=added_asc", []int64{a, b, c}},
		{"?sort=modified_desc", []int64{a, c, b}},
		{"?sort=modified_asc", []int64{b, c, a}},
		{"?sort=title_asc", []int64{b, a, c}},
		{"?sort=title_desc", []int64{c, a, b}},
		{"?sort=nope", []int64{c, b, a}},
	}
	for _, sorted := range cases {
		assertIDs(t, sorted.query, apiResultIDs(api, "/api/bookmarks"+sorted.query), sorted.want...)
	}
}

func TestTheListBreaksTiesByID(t *testing.T) {
	client, api := newAPI(t)
	client.Freeze()
	bookmarks := client.CreateMany(3, factories.Bookmark, func(bookmark *models.Bookmark) { bookmark.Title = "same" })
	a, b, c := bookmarks[0].ID, bookmarks[1].ID, bookmarks[2].ID

	assertIDs(t, "the default", apiResultIDs(api, "/api/bookmarks"), c, b, a)
	assertIDs(t, "added_asc", apiResultIDs(api, "/api/bookmarks?sort=added_asc"), a, b, c)
	assertIDs(t, "title_asc", apiResultIDs(api, "/api/bookmarks?sort=title_asc"), a, b, c)
	assertIDs(t, "title_desc", apiResultIDs(api, "/api/bookmarks?sort=title_desc"), c, b, a)
}

func TestCheckReportsAnExistingBookmark(t *testing.T) {
	client, api := newAPI(t)
	httpclienttest.New(client).Respond("*", httpclienttest.Status(404))

	api.GetJSON("/api/bookmarks/check?url=https://example.com/Page/?b=2%26a=1").
		AssertOK().
		AssertJSON(object{
			"bookmark":           nil,
			"basic_capture_only": false,
			"metadata":           object{"title": "", "description": "", "preview_image_url": ""},
			"auto_tags":          []string{},
		})

	bookmark := apiSave(api, object{"url": "https://example.com/Page/?b=2&a=1"})

	api.GetJSON("/api/bookmarks/check?url=https://EXAMPLE.com/Page?a=1%26b=2").
		AssertOK().
		AssertJSON(object{"bookmark": object{"id": apiID(bookmark), "tags": []string{}}, "auto_tags": []string{}})

	api.GetJSON("/api/bookmarks/check?url=nope").
		AssertBadRequest().
		AssertJSONStructure(object{"message": []any{}, "errors": object{"url": []any{}}})
	api.GetJSON("/api/bookmarks/check").AssertBadRequest()
}

func TestTheListSearches(t *testing.T) {
	_, api := newAPI(t)
	apiSave(api, object{"url": "https://example.com/a", "title": "Alpha guide", "tags": []string{"go"}})
	b := apiSave(api, object{"url": "https://example.com/b", "title": "Bravo", "notes": "all about adrenaline here"})

	api.GetJSON("/api/bookmarks?q=adrenaline").
		AssertOK().
		AssertJSONPath("count", 1).
		AssertJSONPath("results.0.id", apiID(b)).
		AssertJSONPathWhere("results.0.snippet", func(snippet string) bool {
			return strings.Contains(snippet, "**adrenaline**")
		})

	assertEqual(t, "#go", apiCount(api, "/api/bookmarks?q=%23go"), 1)
	assertEqual(t, "alpha or bravo", apiCount(api, "/api/bookmarks?q=alpha%20or%20bravo"), 2)
	assertEqual(t, "not #go, read", apiCount(api, "/api/bookmarks?q=not%20%23go&unread=no"), 1)
	assertEqual(t, "zzz", apiCount(api, "/api/bookmarks?q=zzz"), 0)
	assertEqual(t, "#", apiCount(api, "/api/bookmarks?q=%23"), 2)
	api.GetJSON("/api/bookmarks").AssertJSONPath("results.0.snippet", "")
}

func TestTheListSortsByRelevance(t *testing.T) {
	client, api := newAPI(t)
	title := apiID(apiSave(api, object{"url": "https://example.com/a", "title": "Kubernetes guide"}))
	client.Travel(time.Minute)
	notes := apiID(apiSave(api, object{"url": "https://example.com/b", "title": "Misc", "notes": "about kubernetes"}))

	assertIDs(t, "by relevance", apiResultIDs(api, "/api/bookmarks?q=kubernetes&sort=relevance"), title, notes)
	assertIDs(t, "newest first", apiResultIDs(api, "/api/bookmarks?q=kubernetes"), notes, title)
}

func TestAMalformedSearchIsRejected(t *testing.T) {
	_, api := newAPI(t)

	api.GetJSON("/api/bookmarks?q=(a").
		AssertUnprocessable().
		AssertJSON(object{
			"errors": object{"q": []string{"The search is not valid: expected ')' but found end of query at position 2."}},
		})

	api.GetJSON(fmt.Sprintf("/api/bookmarks?q=%s", strings.Repeat("a", 1025))).
		AssertUnprocessable().
		AssertJSONStructure(object{"errors": object{"q": []any{}}})
	api.GetJSON(fmt.Sprintf("/api/bookmarks?q=%s", strings.Repeat("a", 1024))).AssertOK()
}

func TestDeletingThroughTheAPIRemovesTheBookmarkFromSearch(t *testing.T) {
	client, api := newAPI(t)
	bookmark := apiSave(api, object{"url": "https://example.com/a", "title": "Findable"})
	assertEqual(t, "the matches before", apiCount(api, "/api/bookmarks?q=findable"), 1)

	api.DeleteJSON(bookmarkPath(apiID(bookmark))).AssertNoContent()

	assertEqual(t, "the matches after", apiCount(api, "/api/bookmarks?q=findable"), 0)
	if err := search.Rebuild(client.Context()); err != nil {
		t.Fatal(err)
	}
	assertEqual(t, "the matches after a rebuild", apiCount(api, "/api/bookmarks?q=findable"), 0)
}
