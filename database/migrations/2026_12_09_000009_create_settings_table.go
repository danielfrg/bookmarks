package migrations

import (
	"context"

	"go.laravel.com/schema"
)

// One row: the app's settings.
func createSettingsTable(ctx context.Context) error {
	return schema.Create(ctx, "settings", func(table *schema.Blueprint) {
		table.ID()
		table.Boolean("default_unread")
		table.Integer("items_per_page")
		table.Boolean("favicons_enabled")
		table.Boolean("previews_enabled")
		table.Boolean("wayback_enabled")
		table.Text("auto_tag_rules")
		table.Timestamps()
	})
}
