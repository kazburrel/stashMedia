package commands

import (
	"context"

	"go.laravel.com/console"

	"app/actions"
	"app/services"
)

type PruneDownloads struct{}

func (*PruneDownloads) Name() string { return "downloads:prune" }
func (*PruneDownloads) Description() string {
	return "Remove expired media and mark interrupted jobs as failed"
}
func (*PruneDownloads) Run(ctx context.Context, c *console.Console) error {
	if err := actions.PruneDownloads(ctx, services.From(ctx).Files); err != nil {
		return err
	}
	c.Line("Expired downloads pruned.")
	return nil
}
