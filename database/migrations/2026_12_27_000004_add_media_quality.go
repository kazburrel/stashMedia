package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func addMediaQuality(ctx context.Context) error {
	return schema.Alter(ctx, "media_items", func(table *schema.Blueprint) {
		table.String("quality").Default("original")
		table.String("gif_preset").Default("balanced")
		table.Text("quality_options").Default("[]")
		table.Integer("width").Default(0)
		table.Integer("height").Default(0)
	})
}
