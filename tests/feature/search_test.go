package feature_test

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"

	"app/actions"
	"app/database/factories"
	"app/models"
	"app/services/search"
	"app/support/query"
	"app/tests"
)

// searches runs searches against one test's application.
type searches struct {
	t      *testing.T
	client *laraveltest.Client
}

func (s searches) add(url, title string, tagNames ...string) int64 {
	s.t.Helper()

	// A minute apart, so "newest first" is the reverse of creation order...
	s.client.Travel(time.Minute)

	return mustSave(s.t, s.client, url, actions.BookmarkChanges{Title: &title, Tags: &tagNames}).ID
}

func (s searches) searching(text string) search.Search {
	s.t.Helper()

	expr, err := query.Parse(text)
	if err != nil {
		s.t.Fatalf("parse(%q): %v", text, err)
	}

	return search.Search{Expr: expr, Sort: models.AddedDesc}
}

func (s searches) hits(searched search.Search) []search.Hit {
	s.t.Helper()

	hits, err := searched.Hits(s.client.Context(), 50, 0)
	if err != nil {
		s.t.Fatal(err)
	}

	return hits
}

func (s searches) ids(searched search.Search) []int64 {
	s.t.Helper()

	return hitIDs(s.hits(searched))
}

func (s searches) count(searched search.Search) int {
	s.t.Helper()

	count, err := searched.Count(s.client.Context())
	if err != nil {
		s.t.Fatal(err)
	}

	return count
}

// found is the ids a query matches, sorted.
func (s searches) found(text string) []int64 {
	s.t.Helper()

	ids := s.ids(s.searching(text))
	slices.Sort(ids)

	return ids
}

func (s searches) update(id int64, values db.Values) {
	s.t.Helper()

	bookmark := mustFind(s.t, s.client, id)
	if err := model.Update(s.client.Context(), &bookmark, values); err != nil {
		s.t.Fatal(err)
	}
}

func (s searches) index(id int64) {
	s.t.Helper()

	if err := search.Index(s.client.Context(), id); err != nil {
		s.t.Fatal(err)
	}
}

func (s searches) indexRows() int {
	s.t.Helper()

	rows, err := db.SelectOne[int](s.client.Context(), "SELECT COUNT(*) FROM bookmarks_fts")
	if err != nil {
		s.t.Fatal(err)
	}

	return rows
}

func hitIDs(hits []search.Hit) []int64 {
	ids := make([]int64, 0, len(hits))
	for _, hit := range hits {
		ids = append(ids, hit.Bookmark.ID)
	}

	return ids
}

func assertIDs(t *testing.T, what string, got []int64, want ...int64) {
	t.Helper()

	if !slices.Equal(got, want) {
		t.Errorf("%s: got %v, want %v", what, got, want)
	}
}

func newSearches(t *testing.T) searches {
	return searches{t: t, client: tests.New(t)}
}

func TestWordsMatchAsPrefixesAndPhrasesMatchWhole(t *testing.T) {
	s := newSearches(t)
	a := s.add("https://a.test", "SQLite FTS5")
	s.add("https://b.test", "Other")

	assertIDs(t, "sql", s.found("sql"), a)
	assertIDs(t, "SQLITE", s.found("SQLITE"), a)
	assertIDs(t, `"sqlite fts5"`, s.found(`"sqlite fts5"`), a)
	assertIDs(t, `"fts5 sqlite"`, s.found(`"fts5 sqlite"`))
	assertIDs(t, "lite", s.found("lite"))
}

func TestEveryIndexedFieldIsSearched(t *testing.T) {
	s := newSearches(t)
	id := s.add("https://findme.test/path", "Title", "tagged")
	s.update(id, db.Values{"description": "describing", "notes": "noted"})
	s.index(id)
	s.add("https://b.test", "Other")

	for _, text := range []string{"title", "describing", "noted", "findme", "tagged"} {
		assertIDs(t, text, s.found(text), id)
	}
}

func TestTagsKeywordsAndBooleans(t *testing.T) {
	s := newSearches(t)
	b1 := s.add("https://1.test", "one", "speaking")
	b2 := s.add("https://2.test", "two", "speaking")
	b3 := s.add("https://3.test", "three", "a")
	b4 := s.add("https://4.test", "four", "b")
	b5 := s.add("https://5.test", "five")
	s.update(b1, db.Values{"unread": true})
	all := []int64{b1, b2, b3, b4, b5}

	cases := []struct {
		query string
		want  []int64
	}{
		{"#speaking !unread", []int64{b1}},
		{"#speaking not !unread", []int64{b2}},
		{"#a or #b", []int64{b3, b4}},
		{"not #a", []int64{b1, b2, b4, b5}},
		{"!untagged", []int64{b5}},
		{"!basic", nil},
		{"!noarchive", all},
		{"!noarchive or !basic", all},
		{"!bogus", all},
		{`""`, all},
		{"(#a or #b) four", []int64{b4}},
		{"#SPEAKING", []int64{b1, b2}},
	}
	for _, c := range cases {
		assertIDs(t, c.query, s.found(c.query), c.want...)
		if count := s.count(s.searching(c.query)); count != len(c.want) {
			t.Errorf("%s: counted %d, want %d", c.query, count, len(c.want))
		}
	}
}

func TestArchiveKeywordsFollowTheArchivesABookmarkHas(t *testing.T) {
	s := newSearches(t)
	none := s.add("https://none.test", "none")
	basic := s.add("https://basic.test", "basic")
	full := s.add("https://full.test", "full")
	archive := func(bookmarkID int64, source models.Source) {
		t.Helper()

		err := model.Create(s.client.Context(), &models.Archive{
			BookmarkID:  bookmarkID,
			Source:      source,
			ContentType: "text/html",
			FileName:    "unused.gz",
			DisplayName: "page.html",
			CreatedAt:   s.client.Now(),
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	archive(basic, models.SourceServer)
	archive(full, models.SourceServer)
	archive(full, models.SourceExtension)

	assertIDs(t, "!basic", s.found("!basic"), basic)
	assertIDs(t, "!noarchive", s.found("!noarchive"), none)
	assertIDs(t, "not !basic", s.found("not !basic"), none, full)
	assertIDs(t, "not !noarchive", s.found("not !noarchive"), basic, full)
	assertIDs(t, "!basic or !noarchive", s.found("!basic or !noarchive"), none, basic)
}

func TestUnreadSortingAndPaging(t *testing.T) {
	s := newSearches(t)
	a := s.add("https://a.test", "Charlie")
	b := s.add("https://b.test", "alpha")
	c := s.add("https://c.test", "Bravo")
	d := s.add("https://d.test", "delta")
	s.update(d, db.Values{"unread": true})

	with := func(unread *bool, sort models.Sort) search.Search {
		return search.Search{Unread: unread, Sort: sort}
	}

	assertIDs(t, "newest first", s.ids(with(nil, models.AddedDesc)), d, c, b, a)
	assertIDs(t, "read", s.ids(with(new(false), models.AddedDesc)), c, b, a)
	assertIDs(t, "unread", s.ids(with(new(true), models.AddedDesc)), d)
	if count := s.count(with(new(false), models.AddedDesc)); count != 3 {
		t.Errorf("counted %d read bookmarks, want 3", count)
	}

	assertIDs(t, "oldest first", s.ids(with(nil, models.AddedAsc)), a, b, c, d)
	assertIDs(t, "last modified first", s.ids(with(nil, models.ModifiedDesc)), d, c, b, a)
	assertIDs(t, "first modified first", s.ids(with(nil, models.ModifiedAsc)), a, b, c, d)
	assertIDs(t, "by title", s.ids(with(nil, models.TitleAsc)), b, c, a, d)
	assertIDs(t, "by title, reversed", s.ids(with(nil, models.TitleDesc)), d, a, c, b)
	assertIDs(t, "by relevance", s.ids(with(nil, models.Relevance)), d, c, b, a)

	page, err := with(nil, models.AddedAsc).Hits(s.client.Context(), 2, 1)
	if err != nil {
		t.Fatal(err)
	}
	assertIDs(t, "the second page", hitIDs(page), b, c)
	if count := s.count(with(nil, models.AddedAsc)); count != 4 {
		t.Errorf("counted %d bookmarks, want 4", count)
	}
}

func TestRelevanceRanksTitleHitsOverNotesHits(t *testing.T) {
	s := newSearches(t)
	title := s.add("https://a.test", "Kubernetes guide")
	// The notes-only match is newer, so "newest first" would put it first.
	notes := s.add("https://b.test", "Misc")
	s.update(notes, db.Values{"notes": "all about kubernetes here"})
	s.index(notes)

	byRelevance := func(text string) search.Search {
		searched := s.searching(text)
		searched.Sort = models.Relevance
		searched.Snippets = true

		return searched
	}

	assertIDs(t, "by relevance", s.ids(byRelevance("kubernetes")), title, notes)
	assertIDs(t, "newest first", s.ids(s.searching("kubernetes")), notes, title)

	// No positive text term to rank by: newest first, and no error.
	assertIDs(t, "not kubernetes", s.ids(byRelevance("not kubernetes")))
	if count := s.count(byRelevance("#x or kubernetes")); count != 2 {
		t.Errorf("#x or kubernetes: counted %d, want 2", count)
	}
	assertIDs(t, "#x or kubernetes", s.ids(byRelevance("#x or kubernetes")), notes, title)
}

func TestSnippetsHighlightTheMatchWhenAskedFor(t *testing.T) {
	s := newSearches(t)
	id := s.add("https://a.test", "Plain")
	s.update(id, db.Values{"notes": "The body talks about adrenaline rushes at length."})
	s.index(id)
	s.add("https://b.test", "Other")

	withSnippets := s.searching("adrenaline")
	withSnippets.Snippets = true
	found := s.hits(withSnippets)
	if len(found) != 1 {
		t.Fatalf("found %d hits, want 1", len(found))
	}
	if !strings.Contains(found[0].Snippet, "**adrenaline**") {
		t.Errorf("the snippet is %q", found[0].Snippet)
	}

	without := s.hits(s.searching("adrenaline"))
	if len(without) != 1 || without[0].Snippet != "" {
		t.Errorf("without snippets got %+v", without)
	}

	noText := s.searching("!noarchive")
	noText.Snippets = true
	hits := s.hits(noText)
	if len(hits) != 2 {
		t.Errorf("!noarchive found %d hits, want 2", len(hits))
	}
	for _, hit := range hits {
		if hit.Snippet != "" {
			t.Errorf("a search without text has the snippet %q", hit.Snippet)
		}
	}
}

func TestHostileInputIsNeverReadAsFTSSyntax(t *testing.T) {
	s := newSearches(t)
	s.add("https://a.test", "c++ a:b NEAR title:foo it's")

	inputs := []string{
		"c++",
		`"unclosed`,
		"a:b",
		"NEAR",
		"*",
		"-x",
		"title:foo",
		"'",
		"AND OR",
		`"a" NEAR/2 b`,
		"foo*",
		"^x",
		"a OR",
		"(",
		`\`,
		`say "hi" \" there`,
	}
	for _, input := range inputs {
		expr, err := query.Parse(input)
		if err != nil {
			continue
		}
		searched := search.Search{Expr: expr, Sort: models.Relevance, Snippets: true}

		if _, err := searched.Count(s.client.Context()); err != nil {
			t.Errorf("count %q: %v", input, err)
		}
		if _, err := searched.Hits(s.client.Context(), 50, 0); err != nil {
			t.Errorf("hits %q: %v", input, err)
		}
	}
}

func TestHitsCarryTheirTags(t *testing.T) {
	s := newSearches(t)
	s.add("https://a.test", "Hello", "x", "y")

	found := s.hits(s.searching("hello"))
	if len(found) != 1 {
		t.Fatalf("found %d hits, want 1", len(found))
	}

	if got := found[0].Bookmark.TagNames(); !slices.Equal(got, []string{"x", "y"}) {
		t.Errorf("the hit's tags are %q", got)
	}
}

func TestTheIndexFollowsEveryWrite(t *testing.T) {
	s := newSearches(t)
	ctx := s.client.Context()
	a := s.add("https://a.test", "One", "oldname")
	b := s.add("https://b.test", "Two", "other")
	assertIDs(t, "oldname", s.found("oldname"), a)

	if _, err := actions.RenameTag(ctx, mustFindTag(t, s.client, "oldname"), "newname"); err != nil {
		t.Fatal(err)
	}
	assertIDs(t, "newname, after a rename", s.found("newname"), a)
	assertIDs(t, "oldname, after a rename", s.found("oldname"))

	if _, err := actions.RenameTag(ctx, mustFindTag(t, s.client, "other"), "newname"); err != nil {
		t.Fatal(err)
	}
	assertIDs(t, "newname, after a merge", s.found("newname"), a, b)
	assertIDs(t, "other, after a merge", s.found("other"))
	s.client.AssertDatabaseCount("tags", 1)

	_, err := actions.UpdateBookmark(ctx, mustFind(t, s.client, a), nil, actions.BookmarkChanges{Title: new("Zebra")})
	if err != nil {
		t.Fatal(err)
	}
	assertIDs(t, "zebra", s.found("zebra"), a)
	assertIDs(t, "one", s.found("one"))

	_, err = actions.UpdateBookmark(ctx, mustFind(t, s.client, a), nil, actions.BookmarkChanges{Tags: &[]string{"fresh"}})
	if err != nil {
		t.Fatal(err)
	}
	assertIDs(t, "fresh", s.found("fresh"), a)
	assertIDs(t, "newname, after new tags", s.found("newname"), b)

	if err := actions.DeleteTag(ctx, mustFindTag(t, s.client, "newname")); err != nil {
		t.Fatal(err)
	}
	assertIDs(t, "newname, after its tag is deleted", s.found("newname"))
	assertIDs(t, "two", s.found("two"), b)

	if err := actions.DeleteBookmark(ctx, mustFind(t, s.client, a)); err != nil {
		t.Fatal(err)
	}
	assertIDs(t, "zebra, after its bookmark is deleted", s.found("zebra"))
	if rows := s.indexRows(); rows != 1 {
		t.Errorf("the index has %d rows, want 1", rows)
	}
}

func TestRebuildIndexesRowsWrittenAnotherWay(t *testing.T) {
	s := newSearches(t)
	tag := s.client.Create(factories.Tag)
	bookmark := s.client.Create(factories.Bookmark.Attach("tags", tag), func(b *models.Bookmark) {
		b.Title = "Handmade"
	})
	assertIDs(t, "before the rebuild", s.found("handmade"))

	if err := search.Rebuild(s.client.Context()); err != nil {
		t.Fatal(err)
	}

	assertIDs(t, "handmade", s.found("handmade"), bookmark.ID)
	assertIDs(t, tag.Name, s.found(tag.Name), bookmark.ID)
}

func TestAFailedSaveLeavesNoIndexRow(t *testing.T) {
	s := newSearches(t)
	failure := errors.New("fail after the save")

	err := db.Transaction(s.client.Context(), func(ctx context.Context) error {
		if _, err := actions.SaveBookmark(ctx, "https://a.test", actions.BookmarkChanges{}); err != nil {
			return err
		}

		return failure
	})
	if !errors.Is(err, failure) {
		t.Fatalf("got %v, want %v", err, failure)
	}

	if rows := s.indexRows(); rows != 0 {
		t.Errorf("the index has %d rows, want 0", rows)
	}
	s.client.AssertDatabaseCount("bookmarks", 0)
}
