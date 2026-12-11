// Package resources holds the JSON shapes of the API. Models are never returned directly.
package resources

import (
	"fmt"
	"time"

	"app/models"
)

// Bookmark is the bookmark shape shared by the API's clients.
type Bookmark struct {
	ID               int64               `json:"id"`
	URL              string              `json:"url"`
	Title            string              `json:"title"`
	Description      string              `json:"description"`
	Notes            string              `json:"notes"`
	Tags             []string            `json:"tags"`
	Unread           bool                `json:"unread"`
	FaviconURL       string              `json:"favicon_url"`
	PreviewImageURL  string              `json:"preview_image_url"`
	WebArchiveURL    string              `json:"web_archive_url"`
	DateAdded        time.Time           `json:"date_added"`
	DateModified     time.Time           `json:"date_modified"`
	ArchiveCount     int                 `json:"archive_count"`
	BasicCaptureOnly bool                `json:"basic_capture_only"`
	LatestArchiveURL string              `json:"latest_archive_url"`
	ReaderStatus     models.ReaderStatus `json:"reader_status"`
}

// NewBookmark needs the bookmark's tags and archives loaded (models.Detailed).
func NewBookmark(bookmark models.Bookmark) Bookmark {
	resource := Bookmark{
		ID:               bookmark.ID,
		URL:              bookmark.URL,
		Title:            bookmark.Title,
		Description:      bookmark.Description,
		Notes:            bookmark.Notes,
		Tags:             bookmark.TagNames(),
		Unread:           bookmark.Unread,
		FaviconURL:       fileURL("/favicons", bookmark.FaviconFile),
		PreviewImageURL:  fileURL("/previews", bookmark.PreviewFile),
		DateAdded:        bookmark.CreatedAt,
		DateModified:     bookmark.UpdatedAt,
		ArchiveCount:     len(bookmark.Archives),
		BasicCaptureOnly: bookmark.HasOnlyBasicCaptures(),
		ReaderStatus:     bookmark.ReaderStatus,
	}
	if bookmark.WebArchiveURL != nil {
		resource.WebArchiveURL = *bookmark.WebArchiveURL
	}
	if latest := bookmark.LatestArchive(); latest != nil {
		resource.LatestArchiveURL = fmt.Sprintf("/archives/%d", latest.ID)
	}

	return resource
}

func NewBookmarks(bookmarks []models.Bookmark) []Bookmark {
	resources := make([]Bookmark, 0, len(bookmarks))
	for _, bookmark := range bookmarks {
		resources = append(resources, NewBookmark(bookmark))
	}

	return resources
}

func fileURL(prefix string, file *string) string {
	if file == nil {
		return ""
	}

	return prefix + "/" + *file
}

type Tag struct {
	ID    int64  `json:"id"`
	Name  string `json:"name"`
	Count int    `json:"count"`
}

// NewTag requires the tag's bookmarks to be counted (WithCount("bookmarks")).
func NewTag(tag models.Tag) Tag {
	resource := Tag{ID: tag.ID, Name: tag.Name}
	if tag.BookmarksCount != nil {
		resource.Count = *tag.BookmarksCount
	}

	return resource
}

func NewTags(tags []models.Tag) []Tag {
	resources := make([]Tag, 0, len(tags))
	for _, tag := range tags {
		resources = append(resources, NewTag(tag))
	}

	return resources
}

// Token is an API token without its secret or its hash.
type Token struct {
	ID         int64      `json:"id"`
	Name       string     `json:"name"`
	Prefix     string     `json:"prefix"`
	CreatedAt  time.Time  `json:"created_at"`
	LastUsedAt *time.Time `json:"last_used_at"`
}

func NewToken(token models.APIToken) Token {
	return Token{
		ID:         token.ID,
		Name:       token.Name,
		Prefix:     token.Prefix,
		CreatedAt:  token.CreatedAt,
		LastUsedAt: token.LastUsedAt,
	}
}

type Settings struct {
	DefaultUnread   bool   `json:"default_unread"`
	ItemsPerPage    int64  `json:"items_per_page"`
	FaviconsEnabled bool   `json:"favicons_enabled"`
	PreviewsEnabled bool   `json:"previews_enabled"`
	WaybackEnabled  bool   `json:"wayback_enabled"`
	AutoTagRules    string `json:"auto_tag_rules"`
}

func NewSettings(settings models.Settings) Settings {
	return Settings{
		DefaultUnread:   settings.DefaultUnread,
		ItemsPerPage:    settings.ItemsPerPage,
		FaviconsEnabled: settings.FaviconsEnabled,
		PreviewsEnabled: settings.PreviewsEnabled,
		WaybackEnabled:  settings.WaybackEnabled,
		AutoTagRules:    settings.AutoTagRules,
	}
}

type SavedSearch struct {
	ID           int64               `json:"id"`
	Name         string              `json:"name"`
	Query        string              `json:"query"`
	AnyTags      []string            `json:"any_tags"`
	AllTags      []string            `json:"all_tags"`
	ExcludedTags []string            `json:"excluded_tags"`
	FilterUnread models.FilterUnread `json:"filter_unread"`
	Order        int64               `json:"order"`
	DateCreated  time.Time           `json:"date_created"`
	DateModified time.Time           `json:"date_modified"`
}

func NewSavedSearch(saved models.SavedSearch) SavedSearch {
	return SavedSearch{
		ID:           saved.ID,
		Name:         saved.Name,
		Query:        saved.Search,
		AnyTags:      names(saved.AnyTags.V),
		AllTags:      names(saved.AllTags.V),
		ExcludedTags: names(saved.ExcludedTags.V),
		FilterUnread: saved.FilterUnread,
		Order:        saved.SortOrder,
		DateCreated:  saved.CreatedAt,
		DateModified: saved.UpdatedAt,
	}
}

func NewSavedSearches(saved []models.SavedSearch) []SavedSearch {
	resources := make([]SavedSearch, 0, len(saved))
	for _, savedSearch := range saved {
		resources = append(resources, NewSavedSearch(savedSearch))
	}

	return resources
}

// A list that was never set is still a list in JSON, not null.
func names(list []string) []string {
	if list == nil {
		return []string{}
	}

	return list
}

type Archive struct {
	ID          int64         `json:"id"`
	Source      models.Source `json:"source"`
	ContentType string        `json:"content_type"`
	DisplayName string        `json:"display_name"`
	FileSize    int64         `json:"file_size"`
	CreatedAt   time.Time     `json:"created_at"`
	ViewURL     string        `json:"view_url"`
	DownloadURL string        `json:"download_url"`
}

func NewArchive(archive models.Archive) Archive {
	return Archive{
		ID:          archive.ID,
		Source:      archive.Source,
		ContentType: archive.ContentType,
		DisplayName: archive.DisplayName,
		FileSize:    archive.FileSize,
		CreatedAt:   archive.CreatedAt,
		ViewURL:     fmt.Sprintf("/archives/%d", archive.ID),
		DownloadURL: fmt.Sprintf("/archives/%d/download", archive.ID),
	}
}

func NewArchives(archives []models.Archive) []Archive {
	resources := make([]Archive, 0, len(archives))
	for _, archive := range archives {
		resources = append(resources, NewArchive(archive))
	}

	return resources
}
