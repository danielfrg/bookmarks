package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func createSavedSearchesTable(ctx context.Context) error {
	return schema.Create(ctx, "saved_searches", func(table *schema.Blueprint) {
		table.ID()
		table.String("name")
		table.Text("search").Default("")
		table.JSON("any_tags")
		table.JSON("all_tags")
		table.JSON("excluded_tags")
		table.String("filter_unread").Default("off")
		table.Integer("sort_order").Default(0)
		table.Timestamps()
	})
}
