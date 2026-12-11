package mcp

import (
	"cmp"
	"context"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"

	"app/actions"
	"app/http/requests"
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
		return run(ctx, arguments, searchBookmarks)
	case "read_bookmark":
		return run(ctx, arguments, readBookmark)
	case "list_tags":
		return listTags(ctx)
	case "add_bookmark":
		return run(ctx, arguments, addBookmark)
	default:
		return nil, errUnknownTool
	}
}

// run runs a tool on its arguments, once they fit its input and pass its rules. Arguments a tool
// does not know are ignored.
func run[In, Out any](
	ctx context.Context,
	arguments jsontext.Value,
	tool func(context.Context, In) (Out, error),
) (any, error) {
	var input In
	if err := json.Unmarshal(arguments, &input, jsontext.AllowDuplicateNames(true)); err != nil {
		return nil, refused("Invalid arguments: %s", mismatch(err))
	}

	failed, err := validation.Validate(ctx, &input)
	if err != nil {
		return nil, err
	}
	if len(failed) > 0 {
		var messages []string
		for _, field := range failed {
			messages = append(messages, field.Messages...)
		}

		return nil, refused("Invalid arguments: %s", strings.Join(messages, " "))
	}

	return tool(ctx, input)
}

// mismatch names the argument whose value is not of its type, in the words validation uses.
func mismatch(err error) string {
	failed, ok := errors.AsType[*json.SemanticError](err)
	if !ok || failed.JSONPointer == "" {
		return "The arguments must be an object."
	}

	expected := "a list"
	switch failed.GoType.Kind() {
	case reflect.String:
		expected = "a string"
	case reflect.Int, reflect.Int64:
		expected = "an integer"
	case reflect.Bool:
		expected = "true or false"
	}
	field := strings.ReplaceAll(strings.TrimPrefix(string(failed.JSONPointer), "/"), "/", ".")

	return fmt.Sprintf("The %s field must be %s.", field, expected)
}

type searchInput struct {
	Query  string `json:"query"`
	Limit  int    `json:"limit"`
	Offset int    `json:"offset"`
}

func (in *searchInput) Rules() validation.Rules {
	return validation.For(in,
		rule.Field(&in.Limit, rule.Between(0, maxLimit)),
		rule.Field(&in.Offset, rule.Min(0)),
	)
}

type searchOutput struct {
	Results    []searchHit `json:"results"`
	Total      int         `json:"total"`
	NextOffset *int        `json:"next_offset"`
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

func searchBookmarks(ctx context.Context, in searchInput) (searchOutput, error) {
	expr, err := search.Parse(in.Query)
	if invalid, ok := errors.AsType[*search.InvalidQuery](err); ok {
		return searchOutput{}, refused("query: %s", invalid.Message)
	}
	if err != nil {
		return searchOutput{}, err
	}

	matching := search.Search{Expr: expr, Sort: models.Relevance, Snippets: true}
	total, err := matching.Count(ctx)
	if err != nil {
		return searchOutput{}, err
	}
	hits, err := matching.Hits(ctx, cmp.Or(in.Limit, defaultLimit), in.Offset)
	if err != nil {
		return searchOutput{}, err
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
	if next := in.Offset + len(hits); len(hits) > 0 && next < total {
		output.NextOffset = &next
	}

	return output, nil
}

type readInput struct {
	ID       *int64 `json:"id"`
	Offset   int    `json:"offset"`
	MaxChars int    `json:"max_chars"`
}

func (in *readInput) Rules() validation.Rules {
	return validation.For(in,
		rule.Field(&in.ID, rule.Required),
		rule.Field(&in.Offset, rule.Min(0)),
		rule.Field(&in.MaxChars, rule.Between(0, maxMaxChars)).Label("max_chars"),
	)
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

func readBookmark(ctx context.Context, in readInput) (readOutput, error) {
	bookmark, err := model.Query[models.Bookmark]().With("tags").Find(ctx, *in.ID)
	if db.IsNotFound(err) {
		return readOutput{}, refused("Bookmark not found")
	}
	if err != nil {
		return readOutput{}, err
	}

	text, err := model.Query[models.ReaderText]().WhereEq("bookmark_id", bookmark.ID).First(ctx)
	if db.IsNotFound(err) {
		text.Status = models.ReaderNone
	} else if err != nil {
		return readOutput{}, err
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
		page := reader.Page(text.Markdown, in.Offset, cmp.Or(in.MaxChars, defaultMaxChars))
		if page == nil {
			return readOutput{}, refused("offset: is past the end of the text")
		}
		output.ReaderText = &readerPage{
			Markdown:   page.Markdown,
			Offset:     in.Offset,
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

func listTags(ctx context.Context) (tagsOutput, error) {
	tags, err := model.Query[models.Tag]().WithCount("bookmarks").OrderBy("name").Get(ctx)
	if err != nil {
		return tagsOutput{}, err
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

type addInput struct {
	URL    string   `json:"url"`
	Title  *string  `json:"title"`
	Tags   []string `json:"tags"`
	Notes  *string  `json:"notes"`
	Unread *bool    `json:"unread"`
}

func (in *addInput) Rules() validation.Rules {
	return validation.For(in,
		rule.Field(&in.URL, rule.Required, rule.Max(urls.MaxLength), requests.BookmarkURL),
	)
}

type addOutput struct {
	ID      int64  `json:"id"`
	Created bool   `json:"created"`
	URL     string `json:"url"`
}

func addBookmark(ctx context.Context, in addInput) (addOutput, error) {
	values := db.Values{}
	if in.Title != nil {
		values["title"] = *in.Title
	}
	if in.Notes != nil {
		values["notes"] = *in.Notes
	}
	if in.Unread != nil {
		values["unread"] = *in.Unread
	}
	tags := in.Tags

	existing, err := model.Query[models.Bookmark]().
		With("tags").
		WhereEq("url_normalized", urls.Normalize(in.URL)).
		First(ctx)
	switch {
	case err == nil:
		// What is already there was curated by its owner: only new tags are added.
		values, tags = nil, append(existing.TagNames(), tags...)
	case !db.IsNotFound(err):
		return addOutput{}, err
	}

	saved, err := actions.SaveBookmark(ctx, strings.TrimSpace(in.URL), values, tags)
	if err != nil {
		return addOutput{}, err
	}

	return addOutput{ID: saved.Bookmark.ID, Created: saved.Created, URL: saved.Bookmark.URL}, nil
}

func date(at time.Time) string {
	return at.UTC().Format("2006-01-02T15:04:05Z")
}
