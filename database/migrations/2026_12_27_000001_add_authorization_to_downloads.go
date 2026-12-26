package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func addAuthorizationToDownloads(ctx context.Context) error {
	return schema.Alter(ctx, "downloads", func(table *schema.Blueprint) { table.Boolean("authorized").Default(false) })
}
