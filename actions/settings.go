package actions

import (
	"context"

	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/models"
)

// SettingsChanges are the settings a caller may change; nil leaves one as it is.
type SettingsChanges struct {
	DefaultUnread   *bool
	ItemsPerPage    *int64
	FaviconsEnabled *bool
	PreviewsEnabled *bool
	WaybackEnabled  *bool
	AutoTagRules    *string
}

func UpdateSettings(ctx context.Context, changes SettingsChanges) (models.Settings, error) {
	settings, err := models.CurrentSettings(ctx)
	if err != nil {
		return models.Settings{}, err
	}

	values := db.Values{}
	if changes.DefaultUnread != nil {
		values["default_unread"] = *changes.DefaultUnread
	}
	if changes.ItemsPerPage != nil {
		values["items_per_page"] = *changes.ItemsPerPage
	}
	if changes.FaviconsEnabled != nil {
		values["favicons_enabled"] = *changes.FaviconsEnabled
	}
	if changes.PreviewsEnabled != nil {
		values["previews_enabled"] = *changes.PreviewsEnabled
	}
	if changes.WaybackEnabled != nil {
		values["wayback_enabled"] = *changes.WaybackEnabled
	}
	if changes.AutoTagRules != nil {
		values["auto_tag_rules"] = *changes.AutoTagRules
	}

	if err := model.Update(ctx, &settings, values); err != nil {
		return models.Settings{}, err
	}

	return settings, nil
}
