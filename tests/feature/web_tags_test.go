package feature_test

import (
	"fmt"
	"net/url"
	"testing"

	"go.laravel.com/db"

	"app/database/factories"
	"app/models"
	"app/tests"
)

func named(name string) func(*models.Tag) {
	return func(tag *models.Tag) { tag.Name = name }
}

func TestRenamingRedirectsToTheTagsPage(t *testing.T) {
	client := tests.New(t)
	tag := client.Create(factories.Tag, named("old"))

	client.From("/tags").
		Patch(fmt.Sprintf("/tags/%d", tag.ID), url.Values{"name": {"New"}}).
		AssertRedirect("/tags")

	client.AssertDatabaseHas("tags", db.Values{"id": tag.ID, "name": "new"})
}

func TestRenamingMerges(t *testing.T) {
	client := tests.New(t)
	old := client.Create(factories.Tag, named("old"))
	merged := client.Create(factories.Tag, named("new"))
	client.Create(factories.Bookmark.Attach("tags", old.ID, merged.ID))
	client.Create(factories.Bookmark.Attach("tags", old.ID))

	client.From("/tags").
		Patch(fmt.Sprintf("/tags/%d", old.ID), url.Values{"name": {"new"}}).
		AssertRedirect("/tags")

	client.AssertDatabaseCount("tags", 1)
	client.AssertDatabaseCount("bookmark_tag", 2)
	client.Get("/tags").AssertProp("tags", []map[string]any{{"id": merged.ID, "name": "new", "count": 2}})
}

func TestAnInvalidNameIsAFieldError(t *testing.T) {
	client := tests.New(t)
	tag := client.Create(factories.Tag, named("old"))

	for _, name := range []string{"", "a b"} {
		client.From("/tags").
			Patch(fmt.Sprintf("/tags/%d", tag.ID), url.Values{"name": {name}}).
			AssertRedirectBackWithErrors("name")
	}
}

func TestDeletingRedirectsToTheTagsPage(t *testing.T) {
	client := tests.New(t)
	tag := client.Create(factories.Tag, named("gone"))

	client.From("/tags").
		Delete(fmt.Sprintf("/tags/%d", tag.ID)).
		AssertRedirect("/tags")

	client.AssertDatabaseCount("tags", 0)
}
