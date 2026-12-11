package models

import (
	"context"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/support/autotags"
)

const DefaultItemsPerPage = 30

// Settings is the app's settings: a single row, created with the defaults the first time it is read.
type Settings struct {
	ID int64 `json:"id"`
	// A new bookmark is unread unless the save says otherwise.
	DefaultUnread   bool  `json:"default_unread"`
	ItemsPerPage    int64 `json:"items_per_page"`
	FaviconsEnabled bool  `json:"favicons_enabled"`
	PreviewsEnabled bool  `json:"previews_enabled"`
	// Ask the Wayback Machine to save the page of each new bookmark.
	WaybackEnabled bool `json:"wayback_enabled"`
	// One rule per line, read by support/autotags.
	AutoTagRules string    `json:"auto_tag_rules"`
	CreatedAt    time.Time `json:"created_at"`
	UpdatedAt    time.Time `json:"updated_at"`
}

const settingsID = 1

func (Settings) TableName() string {
	return "settings"
}

func CurrentSettings(ctx context.Context) (Settings, error) {
	settings, _, err := model.FirstOrCreate[Settings](ctx,
		db.Values{"id": settingsID},
		db.Values{
			"default_unread":   false,
			"items_per_page":   DefaultItemsPerPage,
			"favicons_enabled": true,
			"previews_enabled": true,
			"wayback_enabled":  false,
			"auto_tag_rules":   "",
		},
	)

	return settings, err
}

// AutoTagsFor is the tags the auto-tagging rules add to a new bookmark of url.
func (s Settings) AutoTagsFor(url string) []string {
	return NormalizeTagNames(autotags.Tags(s.AutoTagRules, url)...)
}
