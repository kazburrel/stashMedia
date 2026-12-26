package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func createMediaItemsTable(ctx context.Context) error {
	return schema.Create(ctx, "media_items", func(table *schema.Blueprint) {
		table.UUID("id").Primary()
		table.ForeignUUID("download_id").References("downloads").CascadeOnDelete()
		table.String("source_id")
		table.String("run_id").Default("")
		table.Integer("position")
		table.Text("title")
		table.Text("thumbnail")
		table.String("kind")
		table.BigInteger("duration_ms").Default(0)
		table.Boolean("selected").Default(false)
		table.String("format").Default("mp4")
		table.BigInteger("start_ms").Default(0)
		table.BigInteger("end_ms").Default(0)
		table.String("status").Index()
		table.Integer("progress").Default(0)
		table.Text("failure").Default("")
		table.BigInteger("bytes").Default(0)
		table.Timestamps()
		table.Unique("download_id", "position")
	})
}
