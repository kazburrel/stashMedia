package jobs

import (
	"context"
	"time"

	"go.laravel.com/model"
	"go.laravel.com/queue"

	"app/actions"
	"app/models"
	"app/services"
)

type ProcessMediaItem struct {
	EnqueuedAt time.Time `json:"enqueued_at"`
	RunID      string    `json:"run_id"`
	ItemID     string    `json:"item_id"`
}

func (ProcessMediaItem) JobOptions() queue.Options {
	return queue.Options{Queue: "media", Timeout: 4 * time.Minute, RetryFor: 30 * time.Minute, MaxErrors: 1, UniqueFor: 35 * time.Minute}
}
func (j ProcessMediaItem) UniqueID() string { return j.ItemID + ":" + j.RunID }
func (j ProcessMediaItem) Handle(ctx context.Context) error {
	item, err := model.Find[models.MediaItem](ctx, j.ItemID)
	if err != nil {
		return err
	}
	if item.Status != models.Queued || item.RunID != j.RunID {
		return nil
	}
	return withMediaSlot(ctx, func() error {
		logQueueWait(ctx, "processing", j.ItemID, j.EnqueuedAt)
		return actions.ProcessMediaItem(ctx, item, services.From(ctx).Media, services.From(ctx).Files)
	})
}
func (j ProcessMediaItem) Failed(ctx context.Context, err error) error {
	return actions.FailMediaItem(ctx, j.ItemID, j.RunID, err)
}
