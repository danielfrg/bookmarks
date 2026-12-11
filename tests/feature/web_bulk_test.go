package feature_test

import (
	"fmt"
	"testing"

	"go.laravel.com/model"

	"app/actions"
	"app/models"
	"app/tests"
)

func TestSelectedBookmarksAreChangedAndTheListSaysSo(t *testing.T) {
	client := tests.New(t)
	a := savedWith(t, client, "https://a.test", "A")
	b := savedWith(t, client, "https://b.test", "B")
	savedWith(t, client, "https://c.test", "C")

	client.From("/?sort=title_asc").
		PostJSON("/bookmarks/bulk?sort=title_asc&view=1", map[string]any{"ids": []int64{a, b}, "action": "unread"}).
		AssertOK().
		AssertProp("filters.sort", "title_asc").
		AssertProp("viewing", nil).
		AssertFlash("notice", "Updated 2 bookmarks")
	unread, err := model.Query[models.Bookmark]().WhereEq("unread", true).Count(client.Context())
	if err != nil {
		t.Fatal(err)
	}
	wantEqual(t, "the number of unread bookmarks", unread, 2)

	client.From("/").
		PostJSON("/bookmarks/bulk", map[string]any{"ids": []int64{a}, "action": "tag", "tags": []string{"x y"}}).
		AssertFlash("notice", "Updated 1 bookmark")
	client.Get("/?q=%23x").AssertProp("total", 1)
}

func TestAllMatchingUsesTheListsSearch(t *testing.T) {
	client := tests.New(t)
	savedWith(t, client, "https://a.test", "Guide one", "go")
	savedWith(t, client, "https://b.test", "Guide two", "go")
	savedWith(t, client, "https://c.test", "Other", "go")

	client.From("/?q=guide").
		PostJSON("/bookmarks/bulk?q=guide", map[string]any{"all_matching": true, "action": "delete"}).
		AssertRedirect("/?q=guide")

	client.AssertDatabaseCount("bookmarks", 1)
}

func TestAllMatchingFollowsASavedSearch(t *testing.T) {
	client := tests.New(t)
	savedWith(t, client, "https://a.test", "A", "go")
	savedWith(t, client, "https://b.test", "B", "rust")
	saved := savedSearchNamed(t, client, actions.SavedSearchAttributes{Name: "Go", AllTags: []string{"go"}})

	client.From("/").
		PostJSON(fmt.Sprintf("/bookmarks/bulk?saved=%d", saved.ID), map[string]any{"all_matching": true, "action": "delete"}).
		AssertRedirect(listURL("saved=%d", saved.ID))

	client.AssertDatabaseCount("bookmarks", 1)
	client.Get("/?q=%23rust").AssertProp("total", 1)
}

func TestDeletingEverythingIsRefused(t *testing.T) {
	client := tests.New(t)
	id := savedWith(t, client, "https://a.test", "A")

	client.From("/").
		PostJSON("/bookmarks/bulk", map[string]any{"all_matching": true, "action": "delete"}).
		AssertUnprocessable()
	client.From("/").
		PostJSON("/bookmarks/bulk?q=a%20and", map[string]any{"all_matching": true, "action": "read"}).
		AssertUnprocessable()
	client.From("/").
		PostJSON("/bookmarks/bulk", map[string]any{"ids": []int64{id}, "action": "tag"}).
		AssertUnprocessable()

	client.AssertDatabaseCount("bookmarks", 1)
}
