package jobs

import (
	"context"

	"go.laravel.com/date"
	"go.laravel.com/queue"
)

type Dispatcher struct{}

func (Dispatcher) Inspect(ctx context.Context, id string) error {
	_, err := queue.Dispatch(ctx, ProcessDownload{DownloadID: id, EnqueuedAt: date.Now(ctx)})
	return err
}
func (Dispatcher) Process(ctx context.Context, id, runID string) error {
	_, err := queue.Dispatch(ctx, ProcessMediaItem{ItemID: id, RunID: runID, EnqueuedAt: date.Now(ctx)})
	return err
}
