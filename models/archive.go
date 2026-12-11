package models

import (
	"time"

	"go.laravel.com/model"
)

type Source string

const (
	// A full page snapshot from the browser extension.
	SourceExtension Source = "extension"
	// A basic capture fetched by the server, without JavaScript.
	SourceServer Source = "server"
	// A file uploaded by hand.
	SourceUpload Source = "upload"
	// From a one-time migration; nothing creates new ones.
	SourceImport Source = "import"
)

// Archive is a saved full-page file of a bookmark. "Archive" always means the file, never a bookmark state.
type Archive struct {
	ID          int64     `json:"id"`
	BookmarkID  int64     `json:"bookmark_id"`
	Source      Source    `json:"source"`
	ContentType string    `json:"content_type"`
	FileName    string    `json:"-"`
	DisplayName string    `json:"display_name"`
	FileSize    int64     `json:"file_size"`
	CreatedAt   time.Time `json:"created_at"`

	Bookmark *Bookmark `json:"bookmark,omitzero" model:"belongs_to"`
}

// NewestFirst orders archives as the details list them.
func NewestFirst(q *model.Builder[Archive]) *model.Builder[Archive] {
	return q.OrderByDesc("created_at").OrderByDesc("id")
}

// IsReadable reports whether reader text can be extracted from it: HTML and PDF archives.
func (a *Archive) IsReadable() bool {
	return a.ContentType == "text/html" || a.ContentType == "application/pdf"
}
