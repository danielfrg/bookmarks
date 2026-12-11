// Package requests holds the validated input shared by the web and API handlers.
package requests

import (
	"context"
	"io"
	"os"
	"strings"
	"unicode"

	"go.laravel.com/db"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/actions"
	"app/models"
	"app/services/archivefiles"
	"app/services/search"
	"app/support/query"
	"app/support/urls"
)

// BookmarkFields are what a save or an edit may set. A text sent empty clears it; tags sent as a
// list, even an empty one, replace the tags; anything left out, and tags or unread sent as null,
// stay as they are.
type BookmarkFields struct {
	Title       validation.Sometimes[*string] `json:"title"`
	Description validation.Sometimes[*string] `json:"description"`
	Notes       validation.Sometimes[*string] `json:"notes"`
	Tags        []string                      `json:"tags"`
	Unread      *bool                         `json:"unread"`
}

// Values are the columns to write, for actions.SaveBookmark and actions.UpdateBookmark.
func (f *BookmarkFields) Values() db.Values {
	values := db.Values{
		"title":       text(f.Title),
		"description": text(f.Description),
		"notes":       text(f.Notes),
	}
	if f.Unread != nil {
		values["unread"] = *f.Unread
	}

	return values
}

type NewBookmark struct {
	URL string `json:"url"`
	BookmarkFields
}

// BookmarkURL is the rule for a URL a bookmark can have, wherever one is accepted.
var BookmarkURL = rule.Func(func(_ context.Context, field validation.Field) error {
	if !urls.IsValid(field.String()) {
		return field.Fail("The :attribute field must be an http or https URL.")
	}

	return nil
})

func (f *NewBookmark) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.URL, rule.Required, rule.Max(urls.MaxLength), BookmarkURL),
	)
}

type EditBookmark struct {
	URL *string `json:"url"`
	BookmarkFields
}

func (f *EditBookmark) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.URL, rule.Max(urls.MaxLength), BookmarkURL),
	)
}

// Values are the columns to write, with the URL when one was sent.
func (f *EditBookmark) Values() db.Values {
	values := f.BookmarkFields.Values()
	if f.URL != nil {
		values["url"] = *f.URL
	}

	return values
}

type RenameTag struct {
	Name string `json:"name"`
}

func (f *RenameTag) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.Name, rule.Required))
}

// SingleName is the submitted name, normalized, or a validation error when it isn't exactly one tag name.
func (f *RenameTag) SingleName() (string, error) {
	names := models.NormalizeTagNames(f.Name)
	if len(names) != 1 {
		return "", invalid("name", "The name field must be a single tag name.")
	}

	return names[0], nil
}

type NewToken struct {
	Name string `json:"name"`
}

func (f *NewToken) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.Name, rule.Required, rule.Max(100)))
}

type SavedSearch struct {
	Name         string               `json:"name"`
	Query        *string              `json:"query"`
	AnyTags      []string             `json:"any_tags"`
	AllTags      []string             `json:"all_tags"`
	ExcludedTags []string             `json:"excluded_tags"`
	FilterUnread *models.FilterUnread `json:"filter_unread"`
}

func (f *SavedSearch) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Name, rule.Required, rule.Max(255)),
		rule.Field(&f.FilterUnread, rule.In(models.FilterUnreadOff, models.FilterUnreadYes, models.FilterUnreadNo)),
	)
}

// Attributes are the attributes to save, or a validation error when the search text does not parse.
func (f *SavedSearch) Attributes() (actions.SavedSearchAttributes, error) {
	attributes := actions.SavedSearchAttributes{
		Name:         f.Name,
		AnyTags:      f.AnyTags,
		AllTags:      f.AllTags,
		ExcludedTags: f.ExcludedTags,
		FilterUnread: models.FilterUnreadOff,
	}
	if f.Query != nil {
		attributes.Search = *f.Query
	}
	if f.FilterUnread != nil {
		attributes.FilterUnread = *f.FilterUnread
	}

	if _, err := search.Parse(attributes.Search); err != nil {
		return actions.SavedSearchAttributes{}, invalid("query", err.Error())
	}

	return attributes, nil
}

// EditSettings are the settings to change; a setting that is not sent stays as it is.
type EditSettings struct {
	DefaultUnread   *bool                         `json:"default_unread"`
	ItemsPerPage    *int64                        `json:"items_per_page"`
	FaviconsEnabled *bool                         `json:"favicons_enabled"`
	PreviewsEnabled *bool                         `json:"previews_enabled"`
	WaybackEnabled  *bool                         `json:"wayback_enabled"`
	AutoTagRules    validation.Sometimes[*string] `json:"auto_tag_rules"`
}

func (f *EditSettings) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.ItemsPerPage, rule.Min(10), rule.Max(100)),
		rule.Field(&f.AutoTagRules, rule.Max(20000)),
	)
}

// Values are the columns to write, for actions.UpdateSettings.
func (f *EditSettings) Values() db.Values {
	return db.Values{
		"default_unread":   sent(f.DefaultUnread),
		"items_per_page":   sent(f.ItemsPerPage),
		"favicons_enabled": sent(f.FaviconsEnabled),
		"previews_enabled": sent(f.PreviewsEnabled),
		"wayback_enabled":  sent(f.WaybackEnabled),
		"auto_tag_rules":   text(f.AutoTagRules),
	}
}

type NetscapeFile struct {
	File *web.Upload `json:"file"`
}

func (f *NetscapeFile) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.File, rule.Required, rule.Max(16384)))
}

func (f *NetscapeFile) Contents() (string, error) {
	contents, err := os.ReadFile(f.File.Path())

	return strings.ToValidUTF8(string(contents), "�"), err
}

type SavedSearchOrder struct {
	IDs []int64 `json:"ids"`
}

func (f *SavedSearchOrder) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.IDs, rule.Required))
}

type BulkAction string

const (
	BulkDelete          BulkAction = "delete"
	BulkTag             BulkAction = "tag"
	BulkUntag           BulkAction = "untag"
	BulkRead            BulkAction = "read"
	BulkUnread          BulkAction = "unread"
	BulkRefreshMetadata BulkAction = "refresh_metadata"
	BulkCapture         BulkAction = "capture"
	BulkExtract         BulkAction = "extract"
)

var bulkActions = rule.In(
	BulkDelete, BulkTag, BulkUntag, BulkRead, BulkUnread, BulkRefreshMetadata, BulkCapture, BulkExtract,
)

// WithTags is the action to run, or a validation error when it needs tags and none were sent.
func (a BulkAction) WithTags(tags []string) (actions.BulkAction, error) {
	tags = models.NormalizeTagNames(tags...)
	if (a == BulkTag || a == BulkUntag) && len(tags) == 0 {
		return actions.BulkAction{}, invalid("tags", "The tags field is required.")
	}

	kinds := map[BulkAction]actions.BulkKind{
		BulkDelete:          actions.BulkDelete,
		BulkTag:             actions.BulkTag,
		BulkUntag:           actions.BulkUntag,
		BulkRead:            actions.BulkMarkRead,
		BulkUnread:          actions.BulkMarkUnread,
		BulkRefreshMetadata: actions.BulkRefreshMetadata,
		BulkCapture:         actions.BulkCapture,
		BulkExtract:         actions.BulkExtract,
	}

	return actions.BulkAction{Kind: kinds[a], Tags: tags}, nil
}

// BulkSelection is a search that selects bookmarks for a bulk action. Deleting everything it
// matches is refused when it matches every bookmark.
func BulkSelection(matching search.Search, action BulkAction, narrowed bool) (actions.BulkSelection, error) {
	if action == BulkDelete && !narrowed && matching.Unread == nil && matchesEverything(matching.Expr) {
		return actions.BulkSelection{}, invalid("query", "The search must not match every bookmark for a delete; select bookmarks instead.")
	}

	return actions.BulkSelection{Matching: &matching}, nil
}

// No expression, terms without letters or digits (they produce no search tokens) and unknown
// keywords all select every bookmark.
func matchesEverything(expr query.Expr) bool {
	switch expr := expr.(type) {
	case nil:
		return true
	case query.Term:
		return !strings.ContainsFunc(expr.Text, func(c rune) bool {
			return unicode.IsLetter(c) || unicode.IsNumber(c)
		})
	case query.Keyword:
		switch expr.Name {
		case "unread", "untagged", "basic", "noarchive":
			return false
		}

		return true
	case query.And:
		return matchesEverything(expr.Left) && matchesEverything(expr.Right)
	case query.Or:
		return matchesEverything(expr.Left) || matchesEverything(expr.Right)
	default:
		return false
	}
}

type UnreadFilter string

const (
	UnreadYes UnreadFilter = "yes"
	UnreadNo  UnreadFilter = "no"
)

type BulkQuery struct {
	Q      *string       `json:"q"`
	Unread *UnreadFilter `json:"unread"`
}

func (q *BulkQuery) Rules() validation.Rules {
	return validation.For(q, rule.Field(&q.Unread, rule.In(UnreadYes, UnreadNo)))
}

// BulkRequest is the JSON API's bulk request: ids, or a query when there are no ids.
type BulkRequest struct {
	IDs    []int64    `json:"ids"`
	Query  *BulkQuery `json:"query"`
	Action BulkAction `json:"action"`
	Tags   []string   `json:"tags"`
}

func (f *BulkRequest) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.Action, rule.Required, bulkActions))
}

func (f *BulkRequest) Parts() (actions.BulkSelection, actions.BulkAction, error) {
	action, err := f.Action.WithTags(f.Tags)
	if err != nil {
		return actions.BulkSelection{}, actions.BulkAction{}, err
	}

	if len(f.IDs) > 0 {
		return actions.BulkSelection{IDs: f.IDs}, action, nil
	}
	if f.Query == nil {
		return actions.BulkSelection{}, actions.BulkAction{}, invalid("ids", "The ids field is required when no query is given.")
	}

	text := ""
	if f.Query.Q != nil {
		text = *f.Query.Q
	}
	expr, err := search.Parse(text)
	if err != nil {
		return actions.BulkSelection{}, actions.BulkAction{}, invalid("query", err.Error())
	}

	matching := search.Search{Expr: expr, Sort: models.AddedDesc}
	if f.Query.Unread != nil {
		matching.Unread = new(*f.Query.Unread == UnreadYes)
	}

	selection, err := BulkSelection(matching, f.Action, false)

	return selection, action, err
}

// BulkSelectionInput is the web UI's bulk request: the selected ids, or everything the list's
// current search matches.
type BulkSelectionInput struct {
	IDs         []int64    `json:"ids"`
	AllMatching bool       `json:"all_matching"`
	Action      BulkAction `json:"action"`
	Tags        []string   `json:"tags"`
}

func (f *BulkSelectionInput) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.Action, rule.Required, bulkActions))
}

// ArchiveUpload is an archive file sent as a multipart form: the file, and where it came from.
type ArchiveUpload struct {
	Source *models.Source `json:"source"`
	File   *web.Upload    `json:"file"`
}

func (f *ArchiveUpload) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Source, rule.In(models.SourceExtension, models.SourceServer, models.SourceUpload, models.SourceImport)),
		rule.Field(&f.File, rule.Required),
	)
}

// Archive is the archive to store. The import source only labels archives from a one-time migration.
func (f *ArchiveUpload) Archive() (archivefiles.NewArchive, error) {
	source := models.SourceUpload
	if f.Source != nil {
		source = *f.Source
	}
	if source == models.SourceImport {
		return archivefiles.NewArchive{}, invalid("source", "The source field must be extension, server or upload.")
	}

	file, err := f.File.Open()
	if err != nil {
		return archivefiles.NewArchive{}, err
	}
	defer file.Close()

	contents, err := io.ReadAll(file)
	if err != nil {
		return archivefiles.NewArchive{}, err
	}

	return archivefiles.NewArchive{
		Source:      source,
		ContentType: contentType(f.File.ContentType(), contents),
		DisplayName: f.File.Name,
		Contents:    contents,
	}, nil
}

// The type comes from the file's first bytes; a page the detection does not recognise is still HTML.
func contentType(detected string, contents []byte) string {
	if detected != "" && detected != "application/octet-stream" && detected != "text/plain" {
		return detected
	}

	head := strings.ToLower(string(contents[:min(len(contents), 512)]))
	if strings.Contains(head, "<!doctype html") || strings.Contains(head, "<html") {
		return "text/html"
	}

	return "application/octet-stream"
}

func invalid(field, message string) error {
	return &web.InputError{Fields: validation.Errors{{Field: field, Messages: []string{message}}}}
}

// A text field sent empty arrives as null, and means "clear it": the column holds "", never null.
func text(field validation.Sometimes[*string]) validation.Sometimes[string] {
	text := validation.Sometimes[string]{Present: field.Present}
	if field.Value != nil {
		text.Value = *field.Value
	}

	return text
}

// A setting sent as null stays as it is, like one that was not sent.
func sent[T any](field *T) validation.Sometimes[T] {
	if field == nil {
		return validation.Sometimes[T]{}
	}

	return validation.Sometimes[T]{Value: *field, Present: true}
}
