package jobs

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"go.laravel.com/cache"
	"go.laravel.com/date"
	"go.laravel.com/model"
	"go.laravel.com/queue"

	"app/actions"
	"app/models"
	"app/services"
)

type ProcessDownload struct {
	DownloadID string    `json:"download_id"`
	EnqueuedAt time.Time `json:"enqueued_at"`
}

func (ProcessDownload) JobOptions() queue.Options {
	return queue.Options{Queue: "inspections", Timeout: 2 * time.Minute, RetryFor: 10 * time.Minute, MaxErrors: 1, UniqueFor: 15 * time.Minute}
}
func (j ProcessDownload) UniqueID() string { return j.DownloadID }
func (j ProcessDownload) Handle(ctx context.Context) error {
	download, err := model.Find[models.Download](ctx, j.DownloadID)
	if err != nil {
		return err
	}
	if download.Status != models.Queued {
		return nil
	}
	return withSlot(ctx, "inspection", 1, func() error {
		logQueueWait(ctx, "inspection", j.DownloadID, j.EnqueuedAt)
		return actions.InspectDownload(ctx, download, services.From(ctx).Media)
	})
}
func (j ProcessDownload) Failed(ctx context.Context, err error) error {
	return actions.FailDownload(ctx, j.DownloadID, err)
}

func withMediaSlot(ctx context.Context, run func() error) error {
	return withSlot(ctx, "", services.From(ctx).MediaSlots, run)
}

func withSlot(ctx context.Context, kind string, slots int, run func() error) error {
	for slot := range slots {
		lock := cache.Lock(fmt.Sprintf("downloads:%sslot:%d", kind, slot), 5*time.Minute)
		acquired, err := lock.Acquire(ctx)
		if err != nil {
			return err
		}
		if !acquired {
			continue
		}
		defer func() {
			cleanup, stop := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
			defer stop()
			_, _ = lock.Release(cleanup)
		}()
		return run()
	}
	return queue.Release(2 * time.Second)
}

func logQueueWait(ctx context.Context, kind, id string, enqueuedAt time.Time) {
	if !enqueuedAt.IsZero() {
		slog.InfoContext(ctx, "media job started", "stage", kind, "resource_id", id, "queue_wait_ms", max(0, date.Now(ctx).Sub(enqueuedAt).Milliseconds()))
	}
}
