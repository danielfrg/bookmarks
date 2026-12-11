package bookmarks

import (
	"context"
	"strings"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/http/requests"
	"app/http/resources"
	"app/models"
	"app/services"
	"app/services/metadata"
)

// A bookmark opened in a dialog; Bookmark is null when it doesn't exist.
type opened struct {
	ID       int64               `json:"id"`
	Bookmark *resources.Bookmark `json:"bookmark"`
	Archives []resources.Archive `json:"archives"`
	Reader   *readerInfo         `json:"reader"`
}

// A bookmark's reader text without the text.
type readerInfo struct {
	Status      models.ReaderStatus `json:"status"`
	Error       string              `json:"error"`
	WordCount   int64               `json:"word_count"`
	ExtractedAt time.Time           `json:"extracted_at"`
}

// A bookmark opened in the reader; Bookmark is null when it doesn't exist.
type reading struct {
	ID          int64               `json:"id"`
	Bookmark    *resources.Bookmark `json:"bookmark"`
	Status      models.ReaderStatus `json:"status"`
	Error       string              `json:"error"`
	Markdown    string              `json:"markdown"`
	WordCount   int64               `json:"word_count"`
	ExtractedAt *time.Time          `json:"extracted_at"`
}

// The bookmark being added, and the one already saved under its URL, if any.
type draft struct {
	URL      string              `json:"url"`
	Title    string              `json:"title"`
	Existing *resources.Bookmark `json:"existing"`
	// What the page says about itself, to prefill the form. Empty when it cannot be fetched.
	Metadata metadata.Metadata `json:"metadata"`
	// What a new bookmark of this URL gets unless the form says otherwise.
	AutoTags      []string `json:"auto_tags"`
	DefaultUnread bool     `json:"default_unread"`
}

func open(ctx context.Context, id *int64) (*opened, error) {
	if id == nil {
		return nil, nil
	}

	bookmark, err := withReaderText(ctx, *id)
	if err != nil {
		return nil, err
	}

	dialog := opened{ID: *id, Archives: []resources.Archive{}}
	if bookmark == nil {
		return &dialog, nil
	}

	dialog.Bookmark = new(resources.NewBookmark(*bookmark))
	dialog.Archives = resources.NewArchives(bookmark.Archives)
	if text := bookmark.ReaderText; text != nil {
		dialog.Reader = &readerInfo{
			Status:      text.Status,
			Error:       text.Error,
			WordCount:   text.WordCount,
			ExtractedAt: text.ExtractedAt,
		}
	}

	return &dialog, nil
}

func read(ctx context.Context, id *int64) (*reading, error) {
	if id == nil {
		return nil, nil
	}

	bookmark, err := withReaderText(ctx, *id)
	if err != nil {
		return nil, err
	}

	page := reading{ID: *id, Status: models.ReaderNone}
	if bookmark == nil {
		return &page, nil
	}

	page.Bookmark = new(resources.NewBookmark(*bookmark))
	if text := bookmark.ReaderText; text != nil {
		page.Status = text.Status
		page.Error = text.Error
		page.Markdown = text.Markdown
		page.WordCount = text.WordCount
		page.ExtractedAt = &text.ExtractedAt
	}

	return &page, nil
}

func draftOf(ctx context.Context, list requests.ListQuery, settings models.Settings) (*draft, error) {
	if !list.IsAdding() {
		return nil, nil
	}

	url := deref(list.URL)
	adding := draft{
		URL:           url,
		Title:         deref(list.Title),
		AutoTags:      settings.AutoTagsFor(url),
		DefaultUnread: settings.DefaultUnread,
	}
	if url == "" {
		return &adding, nil
	}

	existing, err := found(model.Query[models.Bookmark]().
		Scope(models.Detailed).
		Scope(models.SavedAs(url)).
		First(ctx))
	if err != nil {
		return nil, err
	}

	// Only a new page is looked up: an existing bookmark already has its own title.
	switch {
	case existing != nil:
		adding.Existing = new(resources.NewBookmark(*existing))
	case strings.HasPrefix(url, "http://") || strings.HasPrefix(url, "https://"):
		adding.Metadata = metadata.Lookup(ctx, services.From(ctx).Fetcher, url)
	}

	return &adding, nil
}

// The bookmark a dialog is opened on, with its reader text; nil when it doesn't exist.
func withReaderText(ctx context.Context, id int64) (*models.Bookmark, error) {
	return found(model.Query[models.Bookmark]().Scope(models.Detailed).With("reader_text").Find(ctx, id))
}

// The row of a lookup, or nil when there is none.
func found[T any](row T, err error) (*T, error) {
	if db.IsNotFound(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}

	return &row, nil
}

func deref(text *string) string {
	if text == nil {
		return ""
	}

	return *text
}
