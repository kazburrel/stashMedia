package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func createMisuseReportsTable(ctx context.Context) error {
	return schema.Create(ctx, "misuse_reports", func(table *schema.Blueprint) {
		table.ID()
		table.Text("url")
		table.String("request_id").Default("")
		table.String("email")
		table.Text("reason")
		table.Timestamps()
	})
}
