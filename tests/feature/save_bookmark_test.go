package feature_test

import (
	"errors"
	"fmt"
	"slices"
	"testing"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/actions"
	"app/models"
	"app/tests"
)

func TestSavingANewURLCreatesABookmark(t *testing.T) {
	client := tests.New(t)

	saved, err := actions.SaveBookmark(client.Context(), "https://example.com/a", db.Values{
		"title":  "One",
		"notes":  "notes",
		"unread": true,
	}, []string{"Go", "web"})
	if err != nil {
		t.Fatal(err)
	}

	if !saved.Created {
		t.Fatal("expected a new bookmark")
	}
	bookmark := saved.Bookmark
	if bookmark.URL != "https://example.com/a" || bookmark.URLNormalized != "https://example.com/a" {
		t.Errorf("the URL is %q, normalized %q", bookmark.URL, bookmark.URLNormalized)
	}
	if bookmark.Title != "One" || bookmark.Description != "" || bookmark.Notes != "notes" {
		t.Errorf("got title %q, description %q, notes %q", bookmark.Title, bookmark.Description, bookmark.Notes)
	}
	if !bookmark.Unread {
		t.Error("the bookmark is not unread")
	}
	if got := bookmark.TagNames(); !slices.Equal(got, []string{"go", "web"}) {
		t.Errorf("the tags are %q", got)
	}
	if !bookmark.CreatedAt.Equal(bookmark.UpdatedAt) {
		t.Errorf("created at %v, updated at %v", bookmark.CreatedAt, bookmark.UpdatedAt)
	}
	client.AssertDatabaseCount("bookmarks", 1)
}

func TestSavingTheSamePageAgainMerges(t *testing.T) {
	client := tests.New(t)
	first := mustSave(t, client, "https://Example.com/path/?b=2&a=1", db.Values{"title": "Title", "notes": "notes"}, "Go", "web")

	saved, err := actions.SaveBookmark(client.Context(), "https://example.com/path?a=1&b=2", db.Values{"description": "desc"}, nil)
	if err != nil {
		t.Fatal(err)
	}

	if saved.Created {
		t.Fatal("expected a merge")
	}
	second := saved.Bookmark
	if second.ID != first.ID {
		t.Errorf("merged into bookmark %d, want %d", second.ID, first.ID)
	}
	if second.Title != "Title" || second.Notes != "notes" || second.Description != "desc" {
		t.Errorf("got title %q, notes %q, description %q", second.Title, second.Notes, second.Description)
	}
	if got := second.TagNames(); !slices.Equal(got, []string{"go", "web"}) {
		t.Errorf("the tags are %q", got)
	}
	if second.URL != "https://Example.com/path/?b=2&a=1" {
		t.Errorf("the URL is %q", second.URL)
	}
	client.AssertDatabaseCount("bookmarks", 1)
}

func TestMergingReplacesTagsOnlyWhenGiven(t *testing.T) {
	client := tests.New(t)
	url := "https://example.com/a"
	mustSave(t, client, url, nil, "go", "web")

	kept := mustSave(t, client, url, nil)
	if got := kept.TagNames(); !slices.Equal(got, []string{"go", "web"}) {
		t.Errorf("without tags the bookmark has %q", got)
	}

	replaced := mustSave(t, client, url, nil, "A,B")
	if got := replaced.TagNames(); !slices.Equal(got, []string{"a", "b"}) {
		t.Errorf("with new tags the bookmark has %q", got)
	}

	cleared := mustSave(t, client, url, nil, []string{}...)
	if len(cleared.Tags) != 0 {
		t.Errorf("with no tags the bookmark has %q", cleared.TagNames())
	}
}

func TestMergingBumpsUpdatedAt(t *testing.T) {
	client := tests.New(t)
	first := mustSave(t, client, "https://example.com/a", nil)

	client.Travel(time.Hour)
	second := mustSave(t, client, "https://example.com/a", nil)

	if !second.CreatedAt.Equal(first.CreatedAt) {
		t.Errorf("created at %v, want %v", second.CreatedAt, first.CreatedAt)
	}
	if !second.UpdatedAt.After(first.UpdatedAt) {
		t.Errorf("updated at %v, want after %v", second.UpdatedAt, first.UpdatedAt)
	}
}

func TestUpdateAppliesOnlyTheGivenFields(t *testing.T) {
	client := tests.New(t)
	bookmark := mustSave(t, client, "https://a.example", db.Values{"title": "A", "notes": "n"})

	updated, err := actions.UpdateBookmark(client.Context(), bookmark, db.Values{"title": "A2"}, []string{"X Y"})
	if err != nil {
		t.Fatal(err)
	}

	if updated.Title != "A2" || updated.Notes != "n" || updated.URL != "https://a.example" {
		t.Errorf("got title %q, notes %q, URL %q", updated.Title, updated.Notes, updated.URL)
	}
	if got := updated.TagNames(); !slices.Equal(got, []string{"x", "y"}) {
		t.Errorf("the tags are %q", got)
	}
}

func TestUpdateRejectsAURLAnotherBookmarkHas(t *testing.T) {
	client := tests.New(t)
	a := mustSave(t, client, "https://a.example", nil)
	mustSave(t, client, "https://b.example", nil)

	_, err := actions.UpdateBookmark(client.Context(), a, db.Values{"url": "https://B.example/"}, nil)

	if !errors.Is(err, actions.ErrURLTaken) {
		t.Fatalf("got %v, want %v", err, actions.ErrURLTaken)
	}
	status, ok := errors.AsType[interface {
		error
		StatusCode() int
	}](err)
	if !ok || status.StatusCode() != 409 {
		t.Errorf("the error's status is not 409: %v", err)
	}
}

func TestUpdateAcceptsAnotherSpellingOfItsOwnURL(t *testing.T) {
	client := tests.New(t)
	bookmark := mustSave(t, client, "https://a.example/page", nil)

	updated, err := actions.UpdateBookmark(client.Context(), bookmark, db.Values{"url": "https://A.example/page/"}, nil)
	if err != nil {
		t.Fatal(err)
	}

	if updated.URL != "https://A.example/page/" || updated.URLNormalized != "https://a.example/page" {
		t.Errorf("the URL is %q, normalized %q", updated.URL, updated.URLNormalized)
	}
}

func TestUpdateCanMoveABookmarkToANewURL(t *testing.T) {
	client := tests.New(t)
	bookmark := mustSave(t, client, "https://a.example", nil)

	updated, err := actions.UpdateBookmark(client.Context(), bookmark, db.Values{"url": "https://c.example/New"}, nil)
	if err != nil {
		t.Fatal(err)
	}

	if updated.URL != "https://c.example/New" || updated.URLNormalized != "https://c.example/New" {
		t.Errorf("the URL is %q, normalized %q", updated.URL, updated.URLNormalized)
	}
}

func TestTagsAreReusedNotDuplicated(t *testing.T) {
	client := tests.New(t)

	for _, url := range []string{"https://a.example", "https://b.example"} {
		mustSave(t, client, url, nil, "go")
	}

	client.AssertDatabaseCount("tags", 1)
	client.AssertDatabaseCount("bookmark_tag", 2)
}

func TestABookmarkFromSomewhereElseKeepsItsDates(t *testing.T) {
	client := tests.New(t)
	added := time.Date(2020, 1, 2, 3, 4, 5, 0, time.UTC)
	modified := added.Add(time.Hour)

	both := mustSave(t, client, "https://example.com/b", db.Values{"created_at": added, "updated_at": modified})
	if !both.CreatedAt.Equal(added) || !both.UpdatedAt.Equal(modified) {
		t.Errorf("created at %v, updated at %v, want %v and %v", both.CreatedAt, both.UpdatedAt, added, modified)
	}

	// An imported bookmark that was never modified was last modified when it was added.
	file := fmt.Sprintf(`<DL><DT><A HREF="https://example.com/a" ADD_DATE="%d">A</A></DL>`, added.Unix())
	if _, err := actions.ImportNetscape(client.Context(), file); err != nil {
		t.Fatal(err)
	}
	onlyAdded, err := model.Query[models.Bookmark]().WhereEq("url", "https://example.com/a").First(client.Context())
	if err != nil {
		t.Fatal(err)
	}
	if !onlyAdded.CreatedAt.Equal(added) || !onlyAdded.UpdatedAt.Equal(added) {
		t.Errorf("created at %v, updated at %v, want both %v", onlyAdded.CreatedAt, onlyAdded.UpdatedAt, added)
	}

	// Only a new bookmark takes them.
	merged := mustSave(t, client, "https://example.com/b", db.Values{"created_at": modified, "updated_at": modified})
	if !merged.CreatedAt.Equal(added) || !merged.UpdatedAt.After(modified) {
		t.Errorf("after a merge: created at %v, updated at %v", merged.CreatedAt, merged.UpdatedAt)
	}
}

func TestANewBookmarkTakesItsDefaultsFromTheSettings(t *testing.T) {
	client := tests.New(t)
	_, err := actions.UpdateSettings(client.Context(), db.Values{
		"default_unread": true,
		"auto_tag_rules": "example.com docs",
	})
	if err != nil {
		t.Fatal(err)
	}

	byDefault := mustSave(t, client, "https://example.com/a", nil, "go")
	read := mustSave(t, client, "https://example.net/b", db.Values{"unread": false})
	if !byDefault.Unread || read.Unread {
		t.Errorf("unread by default is %t, and %t when the save says read", byDefault.Unread, read.Unread)
	}
	if got := byDefault.TagNames(); !slices.Equal(got, []string{"docs", "go"}) {
		t.Errorf("the tags are %q", got)
	}
	if len(read.Tags) != 0 {
		t.Errorf("a URL no rule matches got the tags %q", read.TagNames())
	}

	// Saving an existing URL again does not reapply them.
	if _, err := actions.UpdateBookmark(client.Context(), byDefault, db.Values{"unread": false}, []string{}); err != nil {
		t.Fatal(err)
	}
	again := mustSave(t, client, "https://example.com/a", nil)
	if again.Unread || len(again.Tags) != 0 {
		t.Errorf("saving again made it unread %t with the tags %q", again.Unread, again.TagNames())
	}
}
