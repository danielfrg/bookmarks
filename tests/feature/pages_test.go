package feature_test

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"go.laravel.com/httpclienttest"
	"go.laravel.com/laraveltest"

	"app/database/factories"
	"app/models"
	"app/services/search"
	"app/tests"
)

var defaultFilters = map[string]any{"q": "", "filter": "all", "sort": "added_desc", "page": 1, "saved": nil}

func TestTheListPageRendersWithDefaultFilters(t *testing.T) {
	client := tests.New(t)

	client.Get("/").
		AssertOK().
		AssertInertia("Bookmarks/Index").
		AssertProp("filters", defaultFilters).
		AssertInertiaMatches(propCount("bookmarks", 0)).
		AssertProp("total", 0)
}

func TestTheListPageReadsItsFiltersFromTheURL(t *testing.T) {
	client := tests.New(t)

	client.Get("/?q=rust%20%23web&filter=unread&sort=title_asc").
		AssertProp("filters", map[string]any{"q": "rust #web", "filter": "unread", "sort": "title_asc", "page": 1, "saved": nil})
}

func TestInvalidFiltersFallBackToDefaults(t *testing.T) {
	client := tests.New(t)

	client.Get("/?filter=archived&sort=bogus&page=abc").
		AssertOK().
		AssertProp("filters", defaultFilters)

	client.Get("/?page=0").AssertProp("filters.page", 1)
}

func TestTheTagsPageRenders(t *testing.T) {
	client := tests.New(t)

	client.Get("/tags").
		AssertOK().
		AssertInertia("Tags/Index").
		AssertInertiaMatches(propCount("tags", 0))
}

func TestTheSavedSearchesPageRenders(t *testing.T) {
	client := tests.New(t)

	client.Get("/saved").
		AssertOK().
		AssertInertia("SavedSearches/Index").
		AssertInertiaMatches(propCount("saved_searches", 0))
}

func TestEachSettingsSectionRenders(t *testing.T) {
	client := tests.New(t)

	for _, section := range []string{"general", "metadata", "auto-tagging", "import-export", "api"} {
		client.Get("/settings/"+section).
			AssertOK().
			AssertInertia("Settings/Show").
			AssertProp("section", section)
	}
}

func TestSettingsRedirectsToTheGeneralSection(t *testing.T) {
	client := tests.New(t)

	client.Get("/settings").AssertRedirect("/settings/general")
}

func TestUnknownSettingsSectionsAreNotFound(t *testing.T) {
	client := tests.New(t)

	client.Get("/settings/nope").AssertNotFound()
}

func TestUnknownPathsAreNotPages(t *testing.T) {
	client := tests.New(t)

	client.Get("/nope").AssertNotFound()
	client.Get("/bookmarks").AssertMethodNotAllowed()
	client.Get("/bookmarks/1").AssertMethodNotAllowed()
	client.Get("/tags/1").AssertMethodNotAllowed()
}

func TestTheListPageShowsBookmarks(t *testing.T) {
	client := tests.New(t)
	first := client.Create(factories.Bookmark)
	client.Travel(time.Minute)
	tags := client.CreateMany(2, factories.Tag)
	tagged := client.Create(factories.Bookmark.Attach("tags", tags[0].ID, tags[1].ID))
	client.Travel(time.Minute)
	last := client.Create(factories.Bookmark.State(factories.Unread))

	names := []string{tags[0].Name, tags[1].Name}
	slices.Sort(names)

	client.Get("/").
		AssertOK().
		AssertInertia("Bookmarks/Index").
		AssertProp("total", 3).
		AssertProp("page_size", 30).
		AssertInertiaMatches(propCount("bookmarks", 3)).
		AssertProp("bookmarks.0.id", last.ID).
		AssertProp("bookmarks.0.unread", true).
		AssertProp("bookmarks.1.id", tagged.ID).
		AssertProp("bookmarks.1.tags", names).
		AssertProp("bookmarks.2.id", first.ID).
		AssertProp("bookmarks.2.url", first.URL).
		AssertInertiaMatches(propPresent("bookmarks.2.date_added")).
		AssertInertiaMatches(propCount("tags", 2)).
		AssertProp("tags.0.name", names[0]).
		AssertProp("tags.0.count", 1)
}

func TestTheListPageIsPaged(t *testing.T) {
	client := tests.New(t)
	client.CreateMany(31, factories.Bookmark)

	client.Get("/").
		AssertProp("total", 31).
		AssertInertiaMatches(propCount("bookmarks", 30))
	client.Get("/?page=2").
		AssertOK().
		AssertProp("total", 31).
		AssertProp("filters.page", 2).
		AssertInertiaMatches(propCount("bookmarks", 1))
}

func TestAPagePastTheEndRedirectsToTheLastPage(t *testing.T) {
	client := tests.New(t)

	client.Get("/?page=3").AssertRedirect("/")

	client.CreateMany(31, factories.Bookmark)

	client.Get("/?page=9&sort=title_asc").AssertRedirect("/?sort=title_asc&page=2")
	client.Get("/?page=9&q=rust%20%23web&filter=unread").AssertRedirect("/?q=rust+%23web&filter=unread")
}

func TestTheListPageFiltersUnreadAndSorts(t *testing.T) {
	client := tests.New(t)
	banana := client.Create(factories.Bookmark, func(bookmark *models.Bookmark) { bookmark.Title = "banana" })
	client.Travel(time.Minute)
	apple := client.Create(factories.Bookmark.State(factories.Unread), func(bookmark *models.Bookmark) {
		bookmark.Title = "Apple"
	})

	client.Get("/?filter=unread").
		AssertProp("total", 1).
		AssertInertiaMatches(propCount("bookmarks", 1)).
		AssertProp("bookmarks.0.id", apple.ID)
	client.Get("/?sort=title_asc").
		AssertProp("bookmarks.0.id", apple.ID).
		AssertProp("bookmarks.1.id", banana.ID)
	client.Get("/?sort=added_asc").AssertProp("bookmarks.0.id", banana.ID)
}

func TestNoDialogIsOpenByDefault(t *testing.T) {
	client := tests.New(t)

	client.Get("/").
		AssertProp("viewing", nil).
		AssertProp("editing", nil).
		AssertProp("draft", nil)
}

func TestViewAndEditAddTheOpenedBookmark(t *testing.T) {
	client := tests.New(t)
	tag := client.Create(factories.Tag)
	bookmark := client.Create(factories.Bookmark.Attach("tags", tag.ID))

	client.Get(listURL("view=%d", bookmark.ID)).
		AssertOK().
		AssertProp("viewing.id", bookmark.ID).
		AssertProp("viewing.bookmark.id", bookmark.ID).
		AssertProp("viewing.bookmark.tags", []string{tag.Name}).
		AssertProp("editing", nil)

	client.Get(listURL("edit=%d", bookmark.ID)).
		AssertProp("editing.bookmark.url", bookmark.URL).
		AssertProp("viewing", nil)
}

func TestOpeningAMissingBookmarkIsReportedInProps(t *testing.T) {
	client := tests.New(t)
	missing := map[string]any{"id": 999, "bookmark": nil, "archives": []any{}, "reader": nil}

	client.Get("/?view=999").AssertOK().AssertProp("viewing", missing)
	client.Get("/?edit=999").AssertOK().AssertProp("editing", missing)
	client.Get("/?view=abc").AssertOK().AssertProp("viewing", nil)
}

func TestNewAddsADraft(t *testing.T) {
	client := tests.New(t)
	httpclienttest.New(client).Respond("example.com/*", httpclienttest.Text(
		`<html><head><title>Fetched title</title><meta name="description" content="Fetched description"></head></html>`,
	))

	client.Get("/?new=1").
		AssertProp("draft.url", "").
		AssertProp("draft.existing", nil).
		AssertProp("draft.metadata.title", "")

	client.Get("/?new=1&url=https://example.com/a&title=A%20%26%20B").
		AssertProp("draft.url", "https://example.com/a").
		AssertProp("draft.title", "A & B").
		AssertProp("draft.existing", nil).
		AssertProp("draft.metadata.title", "Fetched title").
		AssertProp("draft.metadata.description", "Fetched description")

	bookmark := client.Create(factories.Bookmark, func(bookmark *models.Bookmark) {
		bookmark.URL = "https://example.com/a"
		bookmark.URLNormalized = "https://example.com/a"
	})

	client.Get("/?new=1&url=https://EXAMPLE.com/a/").
		AssertProp("draft.url", "https://EXAMPLE.com/a/").
		AssertProp("draft.existing.id", bookmark.ID)
	client.Get("/?url=https://example.com/a").AssertProp("draft.existing.id", bookmark.ID)
}

func TestAPartialReloadOfADialogSkipsTheList(t *testing.T) {
	client := tests.New(t)
	httpclienttest.New(client)
	client.CreateMany(2, factories.Bookmark)

	page := client.Get("/?new=1&url=https://example.com/a")

	page.ReloadOnly("draft").
		AssertInertiaMatches(propPresent("draft")).
		AssertPropMissing("bookmarks").
		AssertPropMissing("tags")
}

func TestTheTagsPageListsTagsWithCounts(t *testing.T) {
	client := tests.New(t)
	tags := client.CreateMany(2, factories.Tag)
	client.Create(factories.Bookmark.Attach("tags", tags[0].ID))

	expected := []map[string]any{}
	for i, tag := range tags {
		count := 0
		if i == 0 {
			count = 1
		}
		expected = append(expected, map[string]any{"id": tag.ID, "name": tag.Name, "count": count})
	}
	slices.SortFunc(expected, func(a, b map[string]any) int {
		return strings.Compare(a["name"].(string), b["name"].(string))
	})

	client.Get("/tags").AssertProp("tags", expected)
}

func TestTheListPageSearches(t *testing.T) {
	client := tests.New(t)
	tag := client.Create(factories.Tag)
	tagged := client.Create(factories.Bookmark.Attach("tags", tag.ID))
	titled := client.Create(factories.Bookmark, func(bookmark *models.Bookmark) { bookmark.Title = "Findable thing" })
	client.Create(factories.Bookmark)
	rebuildSearch(t, client)

	client.Get("/?q=%23"+tag.Name).
		AssertOK().
		AssertProp("total", 1).
		AssertInertiaMatches(propCount("bookmarks", 1)).
		AssertProp("bookmarks.0.id", tagged.ID).
		AssertProp("search_error", nil)
	client.Get("/?q=findable").
		AssertProp("total", 1).
		AssertProp("bookmarks.0.id", titled.ID)
	client.Get("/?q=zzz").
		AssertOK().
		AssertProp("total", 0).
		AssertInertiaMatches(propCount("bookmarks", 0))
}

func TestASearchIsPagedWithinItsResults(t *testing.T) {
	client := tests.New(t)
	client.CreateMany(31, factories.Bookmark, func(bookmark *models.Bookmark) { bookmark.Title = "Same word" })
	client.CreateMany(5, factories.Bookmark, func(bookmark *models.Bookmark) { bookmark.Title = "Other" })
	rebuildSearch(t, client)

	client.Get("/?q=word&page=2").
		AssertOK().
		AssertProp("total", 31).
		AssertInertiaMatches(propCount("bookmarks", 1))
	client.Get("/?q=word&page=3").AssertRedirect("/?q=word&page=2")
}

func TestAMalformedSearchIsReportedAndFindsNothing(t *testing.T) {
	client := tests.New(t)
	client.CreateMany(2, factories.Bookmark)

	client.Get("/?q=a%20and").
		AssertOK().
		AssertProp("search_error", "The search is not valid: unexpected end of query at position 5.").
		AssertProp("total", 0).
		AssertInertiaMatches(propCount("bookmarks", 0)).
		AssertProp("filters.q", "a and")
}

// The app as it runs without APP_NAME, where the framework falls back to its own name.
func TestThePageIsTitledBookmarksWhenNoNameIsConfigured(t *testing.T) {
	client := tests.New(t, laraveltest.Env(map[string]string{"APP_NAME": "Laravel"}))

	client.Get("/").
		AssertOK().
		AssertSeeHTML(">Bookmarks</title>").
		AssertDontSee("Laravel")
}

func rebuildSearch(t *testing.T, client *laraveltest.Client) {
	t.Helper()

	if err := search.Rebuild(client.Context()); err != nil {
		t.Fatal(fmt.Errorf("rebuilding the search index: %w", err))
	}
}
