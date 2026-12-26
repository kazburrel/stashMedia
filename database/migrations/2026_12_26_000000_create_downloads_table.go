package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func createDownloadsTable(ctx context.Context) error {
	return schema.Create(ctx, "downloads", func(table *schema.Blueprint) {
		table.UUID("id").Primary()
		table.String("owner").Index()
		table.Text("url")
		table.String("status").Index()
		table.Integer("progress").Default(0)
		table.Text("failure").Default("")
		table.BigInteger("mp4_bytes").Default(0)
		table.BigInteger("gif_bytes").Default(0)
		table.Timestamp("expires_at").Index()
		table.Timestamps()
	})
}
