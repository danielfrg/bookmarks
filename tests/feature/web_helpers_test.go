package feature_test

import (
	"fmt"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/webtest"

	"app/actions"
	"app/models"
	"app/services/archivefiles"
)

// listURL is the list page with a query string, such as listURL("view=%d", id).
func listURL(format string, args ...any) string {
	return "/?" + fmt.Sprintf(format, args...)
}

// propCount checks how many items the prop at a path has.
func propCount(path string, count int) func(*webtest.JSON) {
	return func(props *webtest.JSON) { props.Count(path, count) }
}

func propPresent(path string) func(*webtest.JSON) {
	return func(props *webtest.JSON) { props.Has(path) }
}

// savedWith saves a bookmark of url with a title and tags, and returns its id.
func savedWith(t *testing.T, client *laraveltest.Client, url, title string, tags ...string) int64 {
	t.Helper()

	if tags == nil {
		tags = []string{}
	}
	values := db.Values{}
	if title != "" {
		values["title"] = title
	}

	saved, err := actions.SaveBookmark(client.Context(), url, values, tags)
	if err != nil {
		t.Fatal(err)
	}

	return saved.Bookmark.ID
}

func savedSearchNamed(t *testing.T, client *laraveltest.Client, attributes actions.SavedSearchAttributes) models.SavedSearch {
	t.Helper()

	if attributes.FilterUnread == "" {
		attributes.FilterUnread = models.FilterUnreadOff
	}
	saved, err := actions.CreateSavedSearch(client.Context(), attributes)
	if err != nil {
		t.Fatal(err)
	}

	return saved
}

func pageArchive(t *testing.T, client *laraveltest.Client, bookmark models.Bookmark, source models.Source) models.Archive {
	t.Helper()

	archive, err := actions.AddArchive(client.Context(), &bookmark, archivefiles.NewArchive{
		Source:      source,
		ContentType: "text/html",
		DisplayName: "page.html",
		Contents:    []byte("<html><body>Saved</body></html>"),
	})
	if err != nil {
		t.Fatal(err)
	}

	return archive
}

func createdToken(t *testing.T, client *laraveltest.Client, name string) actions.CreatedToken {
	t.Helper()

	created, err := actions.CreateToken(client.Context(), name)
	if err != nil {
		t.Fatal(err)
	}

	return created
}

func wantEqual[T comparable](t *testing.T, what string, got, want T) {
	t.Helper()

	if got != want {
		t.Errorf("%s is %v, want %v", what, got, want)
	}
}
