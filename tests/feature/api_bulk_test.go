package feature_test

import (
	"testing"

	"go.laravel.com/laraveltest"
)

func bulkBookmark(api *laraveltest.Client, url, title string, tags ...string) int64 {
	return apiID(apiSave(api, object{"url": url, "title": title, "tags": tags}))
}

func assertTags(t *testing.T, api *laraveltest.Client, id int64, want ...string) {
	t.Helper()

	if want == nil {
		want = []string{}
	}
	api.GetJSON(bookmarkPath(id)).AssertJSONPath("tags", want)
}

func TestBulkMarksReadAndUnreadByID(t *testing.T) {
	_, api := newAPI(t)
	a := bulkBookmark(api, "https://a.test", "A")
	b := bulkBookmark(api, "https://b.test", "B")
	bulkBookmark(api, "https://c.test", "C")

	api.PostJSON("/api/bookmarks/bulk", object{"ids": []int64{a, b, 999}, "action": "unread"}).
		AssertOK().
		AssertJSON(object{"affected": 2})
	assertEqual(t, "the unread count", apiCount(api, "/api/bookmarks?unread=yes"), 2)

	api.PostJSON("/api/bookmarks/bulk", object{"ids": []int64{a}, "action": "read"}).
		AssertJSON(object{"affected": 1})
	assertEqual(t, "the unread count", apiCount(api, "/api/bookmarks?unread=yes"), 1)
}

func TestBulkTagsAndUntags(t *testing.T) {
	_, api := newAPI(t)
	a := bulkBookmark(api, "https://a.test", "A", "keep")
	b := bulkBookmark(api, "https://b.test", "B")

	api.PostJSON("/api/bookmarks/bulk", object{"ids": []int64{a, b}, "action": "tag", "tags": []string{"New, keep", "x"}}).
		AssertJSON(object{"affected": 2})
	assertTags(t, api, a, "keep", "new", "x")
	assertTags(t, api, b, "keep", "new", "x")
	assertEqual(t, "#new", apiCount(api, "/api/bookmarks?q=%23new"), 2)

	api.PostJSON("/api/bookmarks/bulk", object{"ids": []int64{a, b}, "action": "untag", "tags": []string{"KEEP", "missing"}}).
		AssertJSON(object{"affected": 2})
	assertTags(t, api, a, "new", "x")
	assertEqual(t, "#keep", apiCount(api, "/api/bookmarks?q=%23keep"), 0)

	for _, action := range []string{"tag", "untag"} {
		api.PostJSON("/api/bookmarks/bulk", object{"ids": []int64{a}, "action": action}).
			AssertUnprocessable().
			AssertJSONStructure(object{"errors": object{"tags": []any{}}})
		api.PostJSON("/api/bookmarks/bulk", object{"ids": []int64{a}, "action": action, "tags": []string{" , "}}).
			AssertUnprocessable()
	}
}

func TestBulkActsOnEverythingAQueryMatches(t *testing.T) {
	_, api := newAPI(t)
	a := bulkBookmark(api, "https://a.test", "Guide one", "go")
	bulkBookmark(api, "https://b.test", "Guide two", "go")
	c := bulkBookmark(api, "https://c.test", "Other")

	api.PostJSON("/api/bookmarks/bulk", object{"query": object{"q": "guide"}, "action": "unread"}).
		AssertJSON(object{"affected": 2})
	api.PostJSON("/api/bookmarks/bulk", object{
		"query":  object{"q": "guide", "unread": "yes"},
		"action": "tag",
		"tags":   []string{"seen"},
	}).AssertJSON(object{"affected": 2})
	assertTags(t, api, a, "go", "seen")
	assertTags(t, api, c)

	api.PostJSON("/api/bookmarks/bulk", object{"query": object{"q": "#go"}, "action": "delete"}).
		AssertJSON(object{"affected": 2})
	assertEqual(t, "the bookmarks left", apiCount(api, "/api/bookmarks"), 1)
	assertEqual(t, "the guides left", apiCount(api, "/api/bookmarks?q=guide"), 0)
}

func TestADeleteMustNotMatchEverything(t *testing.T) {
	client, api := newAPI(t)
	bulkBookmark(api, "https://a.test", "A")
	bulkBookmark(api, "https://b.test", "B")

	for _, q := range []string{"", "   ", "#", `""`, "!bogus", "***", "a or !bogus"} {
		api.PostJSON("/api/bookmarks/bulk", object{"query": object{"q": q}, "action": "delete"}).
			AssertUnprocessable().
			AssertJSONStructure(object{"errors": object{"query": []any{}}})
	}
	client.AssertDatabaseCount("bookmarks", 2)

	// The same queries may drive a harmless action, and a real filter may drive a delete.
	api.PostJSON("/api/bookmarks/bulk", object{"query": object{"q": ""}, "action": "read"}).
		AssertJSON(object{"affected": 2})
	api.PostJSON("/api/bookmarks/bulk", object{"query": object{"unread": "no"}, "action": "delete"}).
		AssertJSON(object{"affected": 2})
	client.AssertDatabaseCount("bookmarks", 0)
}

func TestBulkRequestsAreValidated(t *testing.T) {
	client, api := newAPI(t)
	a := bulkBookmark(api, "https://a.test", "A")

	api.PostJSON("/api/bookmarks/bulk", object{"ids": []int64{a}, "action": "explode"}).
		AssertUnprocessable().
		AssertInvalid("action")
	api.PostJSON("/api/bookmarks/bulk", object{"ids": []int64{a}}).
		AssertUnprocessable().
		AssertInvalid("action")
	api.PostJSON("/api/bookmarks/bulk", object{"action": "read"}).
		AssertUnprocessable().
		AssertJSONStructure(object{"errors": object{"ids": []any{}}})
	api.PostJSON("/api/bookmarks/bulk", object{"query": object{"q": "(a"}, "action": "read"}).
		AssertUnprocessable().
		AssertJSONStructure(object{"errors": object{"query": []any{}}})
	api.PostJSON("/api/bookmarks/bulk", object{"query": object{"q": "a", "unread": "maybe"}, "action": "read"}).
		AssertUnprocessable().
		AssertInvalid("query.unread")
	client.PostJSON("/api/bookmarks/bulk", object{"ids": []int64{a}, "action": "delete"}).
		AssertUnauthorized()

	client.AssertDatabaseCount("bookmarks", 1)
}
