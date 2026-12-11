// Package search is full-text search over bookmarks. Nothing outside this package knows how the
// index is stored.
package search

import (
	"context"
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"

	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/models"
	"app/support/query"
)

// Index rewrites the index row of a bookmark from its current fields, tag names and reader text.
// Call it in the same transaction as the write that changed them.
func Index(ctx context.Context, bookmarkID int64) error {
	if err := Remove(ctx, bookmarkID); err != nil {
		return err
	}

	_, err := db.Exec(ctx,
		`INSERT INTO bookmarks_fts (rowid, title, description, notes, url, tags, reader)
		 SELECT b.id, b.title, b.description, b.notes, b.url,
			COALESCE((SELECT group_concat(t.name, ' ') FROM tags t
				JOIN bookmark_tag bt ON bt.tag_id = t.id WHERE bt.bookmark_id = b.id), ''),
			COALESCE((SELECT r.markdown FROM reader_texts r WHERE r.bookmark_id = b.id), '')
		 FROM bookmarks b WHERE b.id = ?`,
		bookmarkID,
	)

	return err
}

func Remove(ctx context.Context, bookmarkID int64) error {
	_, err := db.Exec(ctx, "DELETE FROM bookmarks_fts WHERE rowid = ?", bookmarkID)

	return err
}

// Rebuild rebuilds the whole index, for rows that were not written through the actions.
func Rebuild(ctx context.Context) error {
	return db.Transaction(ctx, func(ctx context.Context) error {
		if _, err := db.Exec(ctx, "DELETE FROM bookmarks_fts"); err != nil {
			return err
		}

		ids, err := model.Query[models.Bookmark]().Pluck[int64](ctx, "id")
		if err != nil {
			return err
		}
		for _, id := range ids {
			if err := Index(ctx, id); err != nil {
				return err
			}
		}

		return nil
	})
}

// InvalidQuery is a search that cannot be run. Its message is for whoever typed the query.
type InvalidQuery struct {
	Message string
}

func (e *InvalidQuery) Error() string {
	return e.Message
}

// Parse parses the text of a search box. A failure is an *InvalidQuery.
func Parse(text string) (query.Expr, error) {
	if utf8.RuneCountInString(text) > query.MaxLength {
		return nil, &InvalidQuery{fmt.Sprintf("The search is longer than %d characters.", query.MaxLength)}
	}

	expr, err := query.Parse(text)
	if err != nil {
		return nil, &InvalidQuery{fmt.Sprintf("The search is not valid: %s.", err)}
	}

	return expr, nil
}

type Search struct {
	Expr   query.Expr
	Unread *bool
	Sort   models.Sort
	// Ask for a highlighted excerpt with each hit.
	Snippets bool
}

type Hit struct {
	// With its tags and archives loaded.
	Bookmark models.Bookmark
	// Empty unless snippets were asked for and the query has text every hit must match.
	Snippet string
}

func (s Search) Count(ctx context.Context) (int, error) {
	return s.matching().Count(ctx)
}

func (s Search) Hits(ctx context.Context, limit, offset int) ([]Hit, error) {
	rank := requiredText(s.Expr)

	matching := s.matching()
	if s.Sort == models.Relevance && rank != "" {
		matching = matching.OrderByRaw(
			`(SELECT bm25(bookmarks_fts, 10, 5, 5, 2, 8, 1) FROM bookmarks_fts
			  WHERE bookmarks_fts MATCH ? AND rowid = bookmarks.id)`,
			rank,
		)
	}
	bookmarks, err := matching.
		Scope(models.Sorted(s.Sort)).
		Scope(models.Detailed).
		Limit(limit).
		Offset(offset).
		Get(ctx)
	if err != nil {
		return nil, err
	}

	snippets := map[int64]string{}
	if s.Snippets && rank != "" && len(bookmarks) > 0 {
		snippets, err = snippetsFor(ctx, rank, model.Keys(bookmarks))
		if err != nil {
			return nil, err
		}
	}

	hits := make([]Hit, 0, len(bookmarks))
	for _, bookmark := range bookmarks {
		hits = append(hits, Hit{Bookmark: bookmark, Snippet: snippets[bookmark.ID]})
	}

	return hits, nil
}

// IDs is the id of every match, in no particular order.
func (s Search) IDs(ctx context.Context) ([]int64, error) {
	return s.matching().Pluck[int64](ctx, "id")
}

func (s Search) matching() *model.Builder[models.Bookmark] {
	matching := model.Query[models.Bookmark]()
	if s.Expr != nil {
		sql, args := condition(s.Expr)
		matching = matching.WhereRaw(sql, args...)
	}
	if s.Unread != nil {
		matching = matching.WhereEq("unread", *s.Unread)
	}

	return matching
}

const (
	hasTag      = "EXISTS (SELECT 1 FROM bookmark_tag bt JOIN tags t ON t.id = bt.tag_id WHERE bt.bookmark_id = bookmarks.id AND t.name = ?)"
	hasAnyTag   = "EXISTS (SELECT 1 FROM bookmark_tag bt WHERE bt.bookmark_id = bookmarks.id)"
	hasArchive  = "EXISTS (SELECT 1 FROM archives a WHERE a.bookmark_id = bookmarks.id)"
	hasFullCopy = "EXISTS (SELECT 1 FROM archives a WHERE a.bookmark_id = bookmarks.id AND a.source <> ?)"
	everything  = "1 = 1"
)

func condition(expr query.Expr) (string, []any) {
	switch expr := expr.(type) {
	case query.Term:
		matcher := ftsMatch(expr.Text, expr.Phrase)
		if matcher == "" {
			return everything, nil
		}

		return "bookmarks.id IN (SELECT rowid FROM bookmarks_fts WHERE bookmarks_fts MATCH ?)", []any{matcher}
	case query.Tag:
		return hasTag, []any{expr.Name}
	case query.Keyword:
		return keyword(expr.Name)
	case query.Not:
		inner, args := condition(expr.Inner)

		return "NOT (" + inner + ")", args
	case query.And:
		return both(expr.Left, "AND", expr.Right)
	case query.Or:
		return both(expr.Left, "OR", expr.Right)
	default:
		return everything, nil
	}
}

func keyword(name string) (string, []any) {
	switch name {
	case "unread":
		return "bookmarks.unread = ?", []any{true}
	case "untagged":
		return "NOT " + hasAnyTag, nil
	case "basic":
		return "(" + hasArchive + " AND NOT " + hasFullCopy + ")", []any{models.SourceServer}
	case "noarchive":
		return "NOT " + hasArchive, nil
	default:
		return everything, nil
	}
}

func both(left query.Expr, operator string, right query.Expr) (string, []any) {
	leftSQL, leftArgs := condition(left)
	rightSQL, rightArgs := condition(right)

	return "(" + leftSQL + " " + operator + " " + rightSQL + ")", append(leftArgs, rightArgs...)
}

// ftsMatch is a safe FTS5 MATCH expression: every token is double-quoted, so no user input is read
// as FTS syntax. The last word of a non-phrase term matches as a prefix. Empty when there are no tokens.
func ftsMatch(text string, phrase bool) string {
	tokens := strings.FieldsFunc(text, func(c rune) bool {
		return !unicode.IsLetter(c) && !unicode.IsNumber(c)
	})
	if len(tokens) == 0 {
		return ""
	}
	if phrase {
		return `"` + strings.Join(tokens, " ") + `"`
	}

	return `"` + strings.Join(tokens, `" "`) + `"*`
}

// requiredText is the MATCH expression of the text every result must contain (the top-level AND
// chain only), so ranking and snippets by it never change which rows match.
func requiredText(expr query.Expr) string {
	parts := []string{}

	var collect func(query.Expr)
	collect = func(expr query.Expr) {
		switch expr := expr.(type) {
		case query.Term:
			if matcher := ftsMatch(expr.Text, expr.Phrase); matcher != "" {
				parts = append(parts, matcher)
			}
		case query.And:
			collect(expr.Left)
			collect(expr.Right)
		}
	}
	collect(expr)

	return strings.Join(parts, " ")
}

func snippetsFor(ctx context.Context, rank string, ids []any) (map[int64]string, error) {
	type snippet struct {
		ID      int64  `db:"id"`
		Snippet string `db:"snippet"`
	}

	rows, err := db.Select[snippet](ctx,
		`SELECT rowid AS id, snippet(bookmarks_fts, -1, '**', '**', '…', 24) AS snippet
		 FROM bookmarks_fts WHERE bookmarks_fts MATCH ? AND rowid IN (?)`,
		rank, db.In(ids),
	)
	if err != nil {
		return nil, err
	}

	snippets := make(map[int64]string, len(rows))
	for _, row := range rows {
		snippets[row.ID] = row.Snippet
	}

	return snippets, nil
}
