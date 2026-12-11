package feature_test

import (
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/database/factories"
	"app/models"
	"app/tests"
)

func TestABookmarkHasTags(t *testing.T) {
	client := tests.New(t)
	bookmark := client.Create(factories.Bookmark)
	tags := client.CreateMany(2, factories.Tag)

	if err := model.Attach(client.Context(), &bookmark, "tags", tags[0].ID, tags[1].ID); err != nil {
		t.Fatal(err)
	}

	loaded, err := model.Query[models.Bookmark]().With("tags").Find(client.Context(), bookmark.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(loaded.Tags) != 2 {
		t.Errorf("the bookmark has %d tags, want 2", len(loaded.Tags))
	}
	client.AssertDatabaseCount("bookmark_tag", 2)
}

func TestDeletingABookmarkRemovesItsTagLinks(t *testing.T) {
	client := tests.New(t)
	bookmark := client.Create(factories.Bookmark.Has("tags", 2, factories.Tag))

	if err := model.Delete(client.Context(), &bookmark); err != nil {
		t.Fatal(err)
	}

	client.AssertDatabaseCount("bookmark_tag", 0)
	client.AssertDatabaseCount("tags", 2)
}

func TestDeletingATagRemovesItsLinks(t *testing.T) {
	client := tests.New(t)
	tag := client.Create(factories.Tag)
	client.CreateMany(2, factories.Bookmark.Attach("tags", tag))

	if err := model.Delete(client.Context(), &tag); err != nil {
		t.Fatal(err)
	}

	client.AssertDatabaseCount("bookmark_tag", 0)
	client.AssertDatabaseCount("bookmarks", 2)
}

func TestNormalizedURLsAreUnique(t *testing.T) {
	client := tests.New(t)
	first := client.Create(factories.Bookmark)

	err := model.Create(client.Context(), &models.Bookmark{
		URL:           "https://example.com/other",
		URLNormalized: first.URLNormalized,
	})

	if !db.IsUniqueViolation(err) {
		t.Errorf("got %v, want a unique violation", err)
	}
}

func TestTagNamesAreUnique(t *testing.T) {
	client := tests.New(t)
	if err := model.Create(client.Context(), &models.Tag{Name: "go"}); err != nil {
		t.Fatal(err)
	}

	err := model.Create(client.Context(), &models.Tag{Name: "go"})

	if !db.IsUniqueViolation(err) {
		t.Errorf("got %v, want a unique violation", err)
	}
}
