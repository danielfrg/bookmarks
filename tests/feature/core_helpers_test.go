package feature_test

import (
	"testing"

	"go.laravel.com/laraveltest"
	"go.laravel.com/model"

	"app/actions"
	"app/models"
)

// saveBookmark saves url with changes and returns the bookmark the save ended on.
func mustSave(t *testing.T, client *laraveltest.Client, url string, changes actions.BookmarkChanges) models.Bookmark {
	t.Helper()

	saved, err := actions.SaveBookmark(client.Context(), url, changes)
	if err != nil {
		t.Fatal(err)
	}

	return saved.Bookmark
}

func mustFind(t *testing.T, client *laraveltest.Client, id int64) models.Bookmark {
	t.Helper()

	bookmark, err := model.Find[models.Bookmark](client.Context(), id)
	if err != nil {
		t.Fatal(err)
	}

	return bookmark
}

func mustFindTag(t *testing.T, client *laraveltest.Client, name string) models.Tag {
	t.Helper()

	tag, err := model.Query[models.Tag]().WhereEq("name", name).First(client.Context())
	if err != nil {
		t.Fatal(err)
	}

	return tag
}
