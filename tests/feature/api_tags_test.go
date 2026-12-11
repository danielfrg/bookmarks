package feature_test

import (
	"fmt"
	"strings"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/laraveltest"

	"app/database/factories"
	"app/models"
)

func apiTag(client *laraveltest.Client, name string) models.Tag {
	return client.Create(factories.Tag, func(tag *models.Tag) { tag.Name = name })
}

func bookmarkTagged(client *laraveltest.Client, tags ...models.Tag) models.Bookmark {
	return client.Create(factories.Bookmark.Attach("tags", tags...))
}

func tagPath(tag models.Tag) string {
	return fmt.Sprintf("/api/tags/%d", tag.ID)
}

func TestTagsAreListedWithCounts(t *testing.T) {
	client, api := newAPI(t)
	b := apiTag(client, "b")
	a := apiTag(client, "a")
	c := apiTag(client, "c")
	bookmarkTagged(client, a, b)
	bookmarkTagged(client, b)

	api.GetJSON("/api/tags").AssertOK().AssertExactJSON([]any{
		object{"id": a.ID, "name": "a", "count": 1},
		object{"id": b.ID, "name": "b", "count": 2},
		object{"id": c.ID, "name": "c", "count": 0},
	})

	if body := api.GetJSON("/api/tags").Body; !strings.HasPrefix(body, fmt.Sprintf(`[{"id":%d,"name":"a","count":1}`, a.ID)) {
		t.Errorf("a tag's keys are not id, name and count, in that order: %s", body)
	}
}

func TestNoTagsIsAnEmptyList(t *testing.T) {
	_, api := newAPI(t)

	api.GetJSON("/api/tags").AssertOK().AssertExactJSON([]any{})
}

func TestRenamingNormalizesTheName(t *testing.T) {
	client, api := newAPI(t)
	old := apiTag(client, "old")
	bookmarkTagged(client, old)

	api.PatchJSON(tagPath(old), object{"name": " New "}).
		AssertOK().
		AssertJSON(object{"id": old.ID, "name": "new", "count": 1})

	client.AssertDatabaseHas("tags", db.Values{"id": old.ID, "name": "new"})
}

func TestRenamingToTheSameNameChangesNothing(t *testing.T) {
	client, api := newAPI(t)
	rust := apiTag(client, "rust")

	api.PatchJSON(tagPath(rust), object{"name": "RUST"}).
		AssertOK().
		AssertJSON(object{"id": rust.ID, "name": "rust", "count": 0})
}

func TestRenamingRejectsAnythingButOneName(t *testing.T) {
	client, api := newAPI(t)
	old := apiTag(client, "old")

	for _, name := range []string{"", "  ", "a b", "a,b", strings.Repeat("a", 65)} {
		api.PatchJSON(tagPath(old), object{"name": name}).
			AssertUnprocessable().
			AssertJSONStructure(object{"errors": object{"name": []any{}}})
	}
	api.PatchJSON(tagPath(old), object{}).AssertUnprocessable()

	client.AssertDatabaseHas("tags", db.Values{"id": old.ID, "name": "old"})
}

func TestRenamingToAnExistingNameMerges(t *testing.T) {
	client, api := newAPI(t)
	old := apiTag(client, "old")
	renamed := apiTag(client, "new")
	both := bookmarkTagged(client, old, renamed)
	onlyOld := bookmarkTagged(client, old)

	api.PatchJSON(tagPath(old), object{"name": "new"}).
		AssertOK().
		AssertJSON(object{"id": renamed.ID, "name": "new", "count": 2})

	client.AssertDatabaseCount("tags", 1)
	client.AssertDatabaseCount("bookmark_tag", 2)
	for _, bookmark := range []models.Bookmark{both, onlyOld} {
		api.GetJSON(bookmarkPath(bookmark.ID)).AssertJSONPath("tags", []string{"new"})
	}
}

func TestDeletingATagRemovesItFromBookmarks(t *testing.T) {
	client, api := newAPI(t)
	gone := apiTag(client, "gone")
	bookmark := bookmarkTagged(client, gone)

	api.DeleteJSON(tagPath(gone)).AssertNoContent()

	client.AssertDatabaseCount("tags", 0)
	api.GetJSON(bookmarkPath(bookmark.ID)).
		AssertOK().
		AssertJSONCount("tags", 0)
}

func TestMissingTagsAreNotFound(t *testing.T) {
	_, api := newAPI(t)

	api.PatchJSON("/api/tags/9999", object{"name": "x"}).AssertNotFound()
	api.DeleteJSON("/api/tags/9999").AssertNotFound()
}
