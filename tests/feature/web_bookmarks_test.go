package feature_test

import (
	"fmt"
	"net/url"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/database/factories"
	"app/models"
	"app/tests"
)

func TestAddingABookmarkRedirectsToItsDetails(t *testing.T) {
	client := tests.New(t)

	response := client.From("/?sort=title_asc&new=1").
		PostJSON("/bookmarks?sort=title_asc&new=1&url=https://example.com/a", map[string]any{
			"url":    "https://example.com/a",
			"title":  "One",
			"tags":   []string{"Go", "web"},
			"unread": true,
		})

	bookmark, err := model.Query[models.Bookmark]().With("tags").First(client.Context())
	if err != nil {
		t.Fatal(err)
	}
	response.AssertRedirect(listURL("sort=title_asc&view=%d", bookmark.ID))
	wantEqual(t, "the title", bookmark.Title, "One")
	wantEqual(t, "unread", bookmark.Unread, true)
	wantEqual(t, "the number of tags", len(bookmark.Tags), 2)
}

func TestAddingAnExistingURLMerges(t *testing.T) {
	client := tests.New(t)
	existing := client.Create(factories.Bookmark, func(bookmark *models.Bookmark) {
		bookmark.URL = "https://example.com/a"
		bookmark.URLNormalized = "https://example.com/a"
		bookmark.Title = "Old"
		bookmark.Notes = "kept"
	})

	client.From("/?new=1").
		Post("/bookmarks", url.Values{"url": {"https://EXAMPLE.com/a/"}, "title": {"New"}}).
		AssertRedirect(listURL("view=%d", existing.ID))

	client.AssertDatabaseCount("bookmarks", 1)
	client.AssertDatabaseHas("bookmarks", db.Values{"id": existing.ID, "title": "New", "notes": "kept"})
}

func TestInvalidInputRedirectsBackWithErrors(t *testing.T) {
	client := tests.New(t)

	client.From("/?new=1").
		Post("/bookmarks", url.Values{"url": {"ftp://x"}, "title": {"typed"}}).
		AssertRedirectBackWithErrors("url").
		AssertSessionHasInput("title", "typed")

	client.AssertDatabaseCount("bookmarks", 0)
}

func TestEditingUpdatesAndRedirectsWhereAsked(t *testing.T) {
	client := tests.New(t)
	bookmark := client.Create(factories.Bookmark)

	client.From(listURL("edit=%d", bookmark.ID)).
		PatchJSON(fmt.Sprintf("/bookmarks/%[1]d?page=1&view=%[1]d", bookmark.ID), map[string]any{
			"title": "Edited",
			"tags":  []string{"x y"},
		}).
		AssertRedirect(listURL("view=%d", bookmark.ID))

	edited, err := model.Query[models.Bookmark]().With("tags").Find(client.Context(), bookmark.ID)
	if err != nil {
		t.Fatal(err)
	}
	wantEqual(t, "the title", edited.Title, "Edited")
	wantEqual(t, "the number of tags", len(edited.Tags), 2)
}

func TestEditingToAnotherBookmarksURLIsAFieldError(t *testing.T) {
	client := tests.New(t)
	taken := client.Create(factories.Bookmark)
	bookmark := client.Create(factories.Bookmark)

	client.From(listURL("edit=%d", bookmark.ID)).
		Patch(fmt.Sprintf("/bookmarks/%d", bookmark.ID), url.Values{"url": {taken.URL}}).
		AssertRedirectBackWithErrors("url")

	client.AssertDatabaseHas("bookmarks", db.Values{"id": bookmark.ID, "url": bookmark.URL})
}

func TestMarkingReadChangesOnlyUnread(t *testing.T) {
	client := tests.New(t)
	bookmark := client.Create(factories.Bookmark.State(factories.Unread))
	if err := model.Update(client.Context(), &bookmark, db.Values{"notes": "n"}); err != nil {
		t.Fatal(err)
	}

	client.From("/?filter=unread").
		Patch(fmt.Sprintf("/bookmarks/%d?filter=unread", bookmark.ID), url.Values{"unread": {"false"}}).
		AssertRedirect("/?filter=unread")

	client.AssertDatabaseHas("bookmarks", db.Values{
		"id":     bookmark.ID,
		"unread": false,
		"notes":  "n",
		"title":  bookmark.Title,
	})
}

func TestDeletingRedirectsToTheListAndRemovesTheBookmark(t *testing.T) {
	client := tests.New(t)
	bookmark := client.Create(factories.Bookmark)

	client.From(listURL("sort=added_asc&view=%d", bookmark.ID)).
		Delete(fmt.Sprintf("/bookmarks/%d?sort=added_asc", bookmark.ID)).
		AssertRedirect("/?sort=added_asc")

	client.AssertDatabaseCount("bookmarks", 0)
}

func TestDeletingTheLastRowOfTheLastPageLandsOnTheNewLastPage(t *testing.T) {
	client := tests.New(t)
	bookmarks := client.CreateMany(31, factories.Bookmark)
	oldest := bookmarks[0]

	client.From("/?page=2").
		Delete(fmt.Sprintf("/bookmarks/%d?page=2", oldest.ID)).
		AssertOK().
		AssertProp("filters.page", 1).
		AssertProp("total", 30).
		AssertInertiaMatches(propCount("bookmarks", 30))
}

func TestChangesToAMissingBookmarkAreNotFound(t *testing.T) {
	client := tests.New(t)

	client.Patch("/bookmarks/999", url.Values{"unread": {"false"}}).AssertNotFound()
	client.Delete("/bookmarks/999").AssertNotFound()
}
