package mcp

import (
	"context"
	"encoding/json/jsontext"
	"errors"
	"fmt"
	"strings"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/actions"
	"app/models"
	"app/services/reader"
	"app/services/search"
	"app/support/urls"
)

// What an agent can do: search, read, list tags and add. Each tool goes through the same actions
// and services as the HTTP API.

const (
	defaultLimit    = 10
	maxLimit        = 50
	defaultMaxChars = 8000
	maxMaxChars     = 30000
)

var errUnknownTool = errors.New("mcp: unknown tool")

// refusal is the agent's mistake, in words it can act on.
type refusal struct {
	message string
}

func (r *refusal) Error() string {
	return r.message
}

func refused(format string, args ...any) error {
	return &refusal{message: fmt.Sprintf(format, args...)}
}

func callTool(ctx context.Context, name string, arguments jsontext.Value) (any, error) {
	switch name {
	case "search_bookmarks":
		return searchBookmarks(ctx, arguments)
	case "read_bookmark":
		return readBookmark(ctx, arguments)
	case "list_tags":
		return listTags(ctx)
	case "add_bookmark":
		return addBookmark(ctx, arguments)
	default:
		return nil, errUnknownTool
	}
}

type searchOutput struct {
	NextOffset *int        `json:"next_offset"`
	Results    []searchHit `json:"results"`
	Total      int         `json:"total"`
}

type searchHit struct {
	ID           int64               `json:"id"`
	Title        string              `json:"title"`
	URL          string              `json:"url"`
	Tags         []string            `json:"tags"`
	DateAdded    string              `json:"date_added"`
	Snippet      string              `json:"snippet"`
	ReaderStatus models.ReaderStatus `json:"reader_status"`
}

func searchBookmarks(ctx context.Context, arguments jsontext.Value) (any, error) {
	var (
		text          string
		limit, offset *int64
	)
	err := decode(arguments,
		field{name: "query", read: intoString(&text)},
		field{name: "limit", read: intoOptionalInteger(&limit)},
		field{name: "offset", read: intoOptionalInteger(&offset)},
	)
	if err != nil {
		return nil, err
	}

	size, ok := within(limit, defaultLimit, maxLimit)
	if !ok {
		return nil, refused("limit: must be between 1 and %d", maxLimit)
	}
	skip, ok := notNegative(offset)
	if !ok {
		return nil, refused("offset: must not be negative")
	}
	expr, err := search.Parse(text)
	if invalid, ok := errors.AsType[*search.InvalidQuery](err); ok {
		return nil, refused("query: %s", invalid.Message)
	}
	if err != nil {
		return nil, err
	}

	matching := search.Search{Expr: expr, Sort: models.Relevance, Snippets: true}
	total, err := matching.Count(ctx)
	if err != nil {
		return nil, err
	}
	hits, err := matching.Hits(ctx, size, skip)
	if err != nil {
		return nil, err
	}

	output := searchOutput{Results: make([]searchHit, 0, len(hits)), Total: total}
	for _, hit := range hits {
		output.Results = append(output.Results, searchHit{
			ID:           hit.Bookmark.ID,
			Title:        hit.Bookmark.Title,
			URL:          hit.Bookmark.URL,
			Tags:         hit.Bookmark.TagNames(),
			DateAdded:    date(hit.Bookmark.CreatedAt),
			Snippet:      hit.Snippet,
			ReaderStatus: hit.Bookmark.ReaderStatus,
		})
	}
	if next := skip + len(hits); len(hits) > 0 && next < total {
		output.NextOffset = &next
	}

	return output, nil
}

type readOutput struct {
	ID           int64               `json:"id"`
	URL          string              `json:"url"`
	Title        string              `json:"title"`
	Description  string              `json:"description"`
	Tags         []string            `json:"tags"`
	Notes        string              `json:"notes"`
	DateAdded    string              `json:"date_added"`
	ReaderText   *readerPage         `json:"reader_text"`
	ReaderStatus models.ReaderStatus `json:"reader_status"`
	ReaderError  *string             `json:"reader_error,omitzero"`
}

type readerPage struct {
	Markdown   string `json:"markdown"`
	Offset     int    `json:"offset"`
	TotalChars int    `json:"total_chars"`
	NextOffset *int   `json:"next_offset"`
	WordCount  int64  `json:"word_count"`
}

func readBookmark(ctx context.Context, arguments jsontext.Value) (any, error) {
	var (
		id               int64
		offset, maxChars *int64
	)
	err := decode(arguments,
		field{name: "id", required: true, read: intoInteger(&id)},
		field{name: "offset", read: intoOptionalInteger(&offset)},
		field{name: "max_chars", read: intoOptionalInteger(&maxChars)},
	)
	if err != nil {
		return nil, err
	}

	size, ok := within(maxChars, defaultMaxChars, maxMaxChars)
	if !ok {
		return nil, refused("max_chars: must be between 1 and %d", maxMaxChars)
	}
	skip, ok := notNegative(offset)
	if !ok {
		return nil, refused("offset: must not be negative")
	}
	bookmark, err := model.Query[models.Bookmark]().With("tags").Find(ctx, id)
	if db.IsNotFound(err) {
		return nil, refused("Bookmark not found")
	}
	if err != nil {
		return nil, err
	}

	text, err := model.Query[models.ReaderText]().WhereEq("bookmark_id", bookmark.ID).First(ctx)
	if db.IsNotFound(err) {
		text.Status = models.ReaderNone
	} else if err != nil {
		return nil, err
	}

	output := readOutput{
		ID:           bookmark.ID,
		URL:          bookmark.URL,
		Title:        bookmark.Title,
		Description:  bookmark.Description,
		Tags:         bookmark.TagNames(),
		Notes:        bookmark.Notes,
		DateAdded:    date(bookmark.CreatedAt),
		ReaderStatus: text.Status,
	}

	switch text.Status {
	case models.ReaderOK:
		page := reader.Page(text.Markdown, skip, size)
		if page == nil {
			return nil, refused("offset: is past the end of the text")
		}
		output.ReaderText = &readerPage{
			Markdown:   page.Markdown,
			Offset:     skip,
			TotalChars: page.TotalChars,
			NextOffset: page.NextOffset,
			WordCount:  text.WordCount,
		}
	case models.ReaderFailed:
		output.ReaderError = &text.Error
	}

	return output, nil
}

type tagsOutput struct {
	Tags []tagCount `json:"tags"`
}

type tagCount struct {
	Name  string `json:"name"`
	Count int    `json:"count"`
}

func listTags(ctx context.Context) (any, error) {
	tags, err := model.Query[models.Tag]().WithCount("bookmarks").OrderBy("name").Get(ctx)
	if err != nil {
		return nil, err
	}

	output := tagsOutput{Tags: make([]tagCount, 0, len(tags))}
	for _, tag := range tags {
		count := tagCount{Name: tag.Name}
		if tag.BookmarksCount != nil {
			count.Count = *tag.BookmarksCount
		}
		output.Tags = append(output.Tags, count)
	}

	return output, nil
}

type addOutput struct {
	ID      int64  `json:"id"`
	Created bool   `json:"created"`
	URL     string `json:"url"`
}

func addBookmark(ctx context.Context, arguments jsontext.Value) (any, error) {
	var (
		url          string
		title, notes *string
		tags         *[]string
		unread       *bool
	)
	err := decode(arguments,
		field{name: "url", required: true, read: intoString(&url)},
		field{name: "title", read: intoOptionalString(&title)},
		field{name: "tags", read: intoOptionalStrings(&tags)},
		field{name: "notes", read: intoOptionalString(&notes)},
		field{name: "unread", read: intoOptionalBool(&unread)},
	)
	if err != nil {
		return nil, err
	}

	if !urls.IsValid(url) {
		return nil, refused("url: must be an http or https URL")
	}

	changes := actions.BookmarkChanges{Title: title, Notes: notes, Tags: tags, Unread: unread}
	existing, err := model.Query[models.Bookmark]().
		With("tags").
		WhereEq("url_normalized", urls.Normalize(url)).
		First(ctx)
	switch {
	case err == nil:
		// What is already there was curated by its owner: only new tags are added.
		kept := existing.TagNames()
		if tags != nil {
			kept = append(kept, *tags...)
		}
		changes = actions.BookmarkChanges{Tags: &kept}
	case !db.IsNotFound(err):
		return nil, err
	}

	saved, err := actions.SaveBookmark(ctx, strings.TrimSpace(url), changes)
	if err != nil {
		return nil, err
	}

	return addOutput{ID: saved.Bookmark.ID, Created: saved.Created, URL: saved.Bookmark.URL}, nil
}

// within is the size asked for, or fallback when none (or zero) was; ok is false outside 1..=most.
func within(asked *int64, fallback, most int) (size int, ok bool) {
	if asked == nil || *asked == 0 {
		return fallback, true
	}
	if *asked < 1 || *asked > int64(most) {
		return 0, false
	}

	return int(*asked), true
}

func notNegative(asked *int64) (offset int, ok bool) {
	if asked == nil {
		return 0, true
	}
	if *asked < 0 || int64(int(*asked)) != *asked {
		return 0, false
	}

	return int(*asked), true
}

func date(at time.Time) string {
	return at.UTC().Format("2006-01-02T15:04:05Z")
}
