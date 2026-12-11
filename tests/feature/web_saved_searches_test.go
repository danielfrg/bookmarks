package feature_test

import (
	"fmt"
	"net/url"
	"slices"
	"testing"

	"go.laravel.com/model"

	"app/actions"
	"app/models"
	"app/tests"
)

func TestThePageListsSavedSearchesInOrder(t *testing.T) {
	client := tests.New(t)
	first := savedSearchNamed(t, client, actions.SavedSearchAttributes{Name: "First"})
	second := savedSearchNamed(t, client, actions.SavedSearchAttributes{Name: "Second"})
	if err := actions.ReorderSavedSearches(client.Context(), []int64{second.ID, first.ID}); err != nil {
		t.Fatal(err)
	}
	savedWith(t, client, "https://a.test", "", "zeta", "alpha")

	client.Get("/saved").
		AssertOK().
		AssertInertia("SavedSearches/Index").
		AssertInertiaMatches(propCount("saved_searches", 2)).
		AssertProp("saved_searches.0.name", "Second").
		AssertProp("saved_searches.0.order", 1).
		AssertProp("saved_searches.1.name", "First").
		AssertProp("tag_names", []string{"alpha", "zeta"})
}

func TestCreatingUpdatingAndDeletingRedirectToThePage(t *testing.T) {
	client := tests.New(t)

	client.From("/saved").
		PostJSON("/saved-searches", map[string]any{
			"name":          "Reading",
			"query":         "guide",
			"all_tags":      []string{"Web"},
			"filter_unread": "yes",
		}).
		AssertRedirect("/saved")
	saved, err := model.Query[models.SavedSearch]().First(client.Context())
	if err != nil {
		t.Fatal(err)
	}
	wantEqual(t, "the name", saved.Name, "Reading")
	wantEqual(t, "the search", saved.Search, "guide")
	if !slices.Equal(saved.AllTags.V, []string{"web"}) {
		t.Errorf("the tags are %v, want [web]", saved.AllTags.V)
	}
	wantEqual(t, "the unread filter", saved.FilterUnread, models.FilterUnreadYes)

	client.From("/saved").
		PutJSON(fmt.Sprintf("/saved-searches/%d", saved.ID), map[string]any{"name": "Renamed"}).
		AssertRedirect("/saved")
	saved, err = model.Find[models.SavedSearch](client.Context(), saved.ID)
	if err != nil {
		t.Fatal(err)
	}
	wantEqual(t, "the name", saved.Name, "Renamed")
	wantEqual(t, "the search", saved.Search, "")

	client.From("/saved").
		Delete(fmt.Sprintf("/saved-searches/%d", saved.ID)).
		AssertRedirect("/saved")
	client.AssertDatabaseCount("saved_searches", 0)
}

func TestInvalidInputIsAFieldError(t *testing.T) {
	client := tests.New(t)

	client.From("/saved").
		Post("/saved-searches", url.Values{"name": {""}}).
		AssertRedirectBackWithErrors("name")
	client.From("/saved").
		Post("/saved-searches", url.Values{"name": {"x"}, "query": {"a and"}}).
		AssertRedirectBackWithErrors("query")

	client.AssertDatabaseCount("saved_searches", 0)
}

func TestReorderingRedirectsToThePage(t *testing.T) {
	client := tests.New(t)
	first := savedSearchNamed(t, client, actions.SavedSearchAttributes{Name: "First"})
	second := savedSearchNamed(t, client, actions.SavedSearchAttributes{Name: "Second"})

	client.From("/saved").
		PostJSON("/saved-searches/reorder", map[string]any{"ids": []int64{second.ID, first.ID}}).
		AssertRedirect("/saved")

	client.Get("/saved").AssertProp("saved_searches.0.name", "Second")
}

func TestTheListPageAppliesASavedSearch(t *testing.T) {
	client := tests.New(t)
	savedWith(t, client, "https://a.test", "", "go")
	savedWith(t, client, "https://b.test", "", "go")
	savedWith(t, client, "https://c.test", "", "rust")
	saved := savedSearchNamed(t, client, actions.SavedSearchAttributes{Name: "Go", AllTags: []string{"go"}})

	client.Get(listURL("saved=%d", saved.ID)).
		AssertOK().
		AssertProp("filters.saved", saved.ID).
		AssertProp("total", 2).
		AssertInertiaMatches(propCount("bookmarks", 2)).
		AssertInertiaMatches(propCount("saved_searches", 1)).
		AssertProp("saved_searches.0.name", "Go")
	client.Get("/").
		AssertProp("filters.saved", nil).
		AssertProp("total", 3)
	client.Get(listURL("saved=%d&page=5&sort=title_asc", saved.ID)).
		AssertRedirect(listURL("sort=title_asc&saved=%d", saved.ID))
}

func TestASavedSearchThatIsGoneIsDroppedWithANotice(t *testing.T) {
	client := tests.New(t)
	savedWith(t, client, "https://a.test", "", "go")

	client.Get("/?saved=999&q=%23go").
		AssertOK().
		AssertProp("filters.saved", nil).
		AssertProp("filters.q", "#go").
		AssertProp("total", 1).
		AssertFlash("notice", "That saved search no longer exists.")
}
