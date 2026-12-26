package commands

import (
	"context"

	"go.laravel.com/schedule"

	"app/actions"
	"app/services"
)

func Schedule(ctx context.Context, s *schedule.Schedule) {
	s.Call("downloads:prune", func(ctx context.Context) error { return actions.PruneDownloads(ctx, services.From(ctx).Files) }).EveryFiveMinutes().WithoutOverlapping()
}
