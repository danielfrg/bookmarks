package feature_test

import (
	"fmt"
	"slices"
	"testing"

	"go.laravel.com/laraveltest"
)

func savedSearchPath(saved object) string {
	return fmt.Sprintf("/api/saved-searches/%d", apiID(saved))
}

func sortedResultIDs(api *laraveltest.Client, path string) []int64 {
	ids := apiResultIDs(api, path)
	slices.Sort(ids)

	return ids
}

func TestSavedSearchesAreCreatedListedAndShown(t *testing.T) {
	_, api := newAPI(t)

	res := api.PostJSON("/api/saved-searches", object{
		"name":          "Reading",
		"query":         "guide",
		"any_tags":      []string{"Go, rust"},
		"all_tags":      []string{"Web"},
		"excluded_tags": []string{"old"},
		"filter_unread": "yes",
	}).AssertCreated()
	created := res.JSON[object]()

	assertKeys(t, res,
		"id",
		"name",
		"query",
		"any_tags",
		"all_tags",
		"excluded_tags",
		"filter_unread",
		"order",
		"date_created",
		"date_modified",
	)
	res.AssertJSON(object{
		"name":          "Reading",
		"query":         "guide",
		"any_tags":      []string{"go", "rust"},
		"all_tags":      []string{"web"},
		"excluded_tags": []string{"old"},
		"filter_unread": "yes",
		"order":         1,
	})

	api.PostJSON("/api/saved-searches", object{"name": "Bare"}).
		AssertCreated().
		AssertJSONPath("order", 2).
		AssertJSONPath("query", "").
		AssertJSONPath("any_tags", []string{}).
		AssertJSONPath("filter_unread", "off")

	api.GetJSON("/api/saved-searches").
		AssertOK().
		AssertJSON([]any{object{"name": "Reading"}, object{"name": "Bare"}}).
		AssertJSONCount("", 2)
	api.GetJSON(savedSearchPath(created)).
		AssertOK().
		AssertJSON(object{"name": "Reading"})
	api.GetJSON("/api/saved-searches/999").AssertNotFound()
}

func TestSavedSearchesAreValidated(t *testing.T) {
	client, api := newAPI(t)

	cases := []struct {
		body  object
		field string
	}{
		{object{"name": ""}, "name"},
		{object{"name": "   "}, "name"},
		{object{}, "name"},
		{object{"name": "x", "query": "(a"}, "query"},
		{object{"name": "x", "filter_unread": "maybe"}, "filter_unread"},
	}
	for _, invalid := range cases {
		api.PostJSON("/api/saved-searches", invalid.body).
			AssertUnprocessable().
			AssertJSONStructure(object{"errors": object{invalid.field: []any{}}})
	}

	client.AssertDatabaseCount("saved_searches", 0)
}

func TestUpdatingReplacesTheFieldsAndKeepsTheOrder(t *testing.T) {
	_, api := newAPI(t)
	api.PostJSON("/api/saved-searches", object{"name": "First"}).AssertCreated()
	second := api.PostJSON("/api/saved-searches", object{
		"name":          "Second",
		"query":         "old",
		"all_tags":      []string{"a"},
		"filter_unread": "no",
	}).JSON[object]()
	path := savedSearchPath(second)

	api.PutJSON(path, object{"name": "Renamed", "any_tags": []string{"b"}}).
		AssertOK().
		AssertJSON(object{
			"id":            apiID(second),
			"name":          "Renamed",
			"query":         "",
			"any_tags":      []string{"b"},
			"all_tags":      []string{},
			"filter_unread": "off",
			"order":         2,
		})
	api.PutJSON(path, object{"name": ""}).AssertUnprocessable()
	api.PutJSON("/api/saved-searches/999", object{"name": "x"}).AssertNotFound()

	api.DeleteJSON(path).AssertNoContent()
	api.GetJSON(path).AssertNotFound()
	api.DeleteJSON(path).AssertNotFound()
}

func TestSavedSearchesAreReordered(t *testing.T) {
	_, api := newAPI(t)
	saved := []int64{}
	for _, name := range []string{"a", "b", "c"} {
		saved = append(saved, apiID(api.PostJSON("/api/saved-searches", object{"name": name}).JSON[object]()))
	}

	api.PostJSON("/api/saved-searches/reorder", object{"ids": []int64{saved[2], saved[0], saved[1]}}).
		AssertNoContent()

	api.GetJSON("/api/saved-searches").AssertJSON([]any{
		object{"name": "c", "order": 1},
		object{"name": "a", "order": 2},
		object{"name": "b", "order": 3},
	})

	api.PostJSON("/api/saved-searches/reorder", object{"ids": []int64{saved[0], 999}}).AssertNotFound()
	api.GetJSON("/api/saved-searches").
		AssertJSON([]any{object{"name": "c"}, object{"name": "a"}, object{"name": "b"}})
}

func TestTheListAppliesASavedSearch(t *testing.T) {
	_, api := newAPI(t)
	bookmark := func(url, title string, unread bool, tags ...string) int64 {
		return apiID(apiSave(api, object{"url": url, "title": title, "tags": tags, "unread": unread}))
	}
	goUnread := bookmark("https://1.test", "Go guide", true, "go", "web")
	goRead := bookmark("https://2.test", "Go guide two", false, "go", "web")
	rust := bookmark("https://3.test", "Rust guide", true, "rust", "web")
	bookmark("https://4.test", "Old guide", true, "go", "web", "old")
	bookmark("https://5.test", "Other", true, "go")

	saved := api.PostJSON("/api/saved-searches", object{
		"name":          "Reading",
		"query":         "guide",
		"any_tags":      []string{"go", "rust"},
		"all_tags":      []string{"web"},
		"excluded_tags": []string{"old"},
		"filter_unread": "yes",
	}).JSON[object]()
	path := fmt.Sprintf("/api/bookmarks?saved_search=%d", apiID(saved))

	assertEqual(t, "the count", apiCount(api, path), 2)
	assertIDs(t, "the saved search", sortedResultIDs(api, path), goUnread, rust)

	assertIDs(t, "narrowed by a search", sortedResultIDs(api, path+"&q=rust"), rust)
	assertIDs(t, "narrowed to read", sortedResultIDs(api, path+"&unread=no"))
	api.GetJSON("/api/bookmarks?saved_search=999").AssertNotFound()

	reads := api.PostJSON("/api/saved-searches", object{"name": "Read", "filter_unread": "no"}).JSON[object]()
	assertIDs(t, "the read ones", sortedResultIDs(api, fmt.Sprintf("/api/bookmarks?saved_search=%d", apiID(reads))), goRead)
}
