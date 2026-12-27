package actions

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/artifacts"
	"app/media"
	"app/models"
)

func ProcessMediaItem(ctx context.Context, item models.MediaItem, pipeline media.Pipeline, files artifacts.Store) error {
	parent, err := model.Find[models.Download](ctx, item.DownloadID)
	if err != nil {
		return err
	}
	if parent.Status == models.Cancelled || !parent.Authorized || !parent.ExpiresAt.After(date.Now(ctx)) {
		_, err := db.Table("media_items").WhereEq("id", item.ID).WhereEq("run_id", item.RunID).WhereEq("status", models.Queued).Update(ctx, db.Values{"status": models.Cancelled, "updated_at": date.Now(ctx)})
		return err
	}
	claimed, err := db.Table("media_items").WhereEq("id", item.ID).WhereEq("run_id", item.RunID).WhereEq("status", models.Queued).Update(ctx, db.Values{"status": models.Downloading, "updated_at": date.Now(ctx)})
	if err != nil || claimed == 0 {
		return err
	}
	key := ItemKey(item)
	workspace, err := files.Prepare(ctx, key)
	if err != nil {
		return err
	}

	runCtx, cancel := context.WithCancelCause(ctx)
	done := make(chan struct{})
	go watchMediaItem(runCtx, cancel, item, files, done)
	defer func() { cancel(nil); <-done }()
	keep := false
	defer func() {
		if !keep {
			cleanup, stop := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
			defer stop()
			_ = files.Remove(cleanup, key)
		}
	}()
	lastStage, lastProgress := "", -1
	started := time.Now()
	request := media.Request{Quality: item.Quality, GIFPreset: item.GIFPreset, Metadata: item.Metadata, DurationMS: item.DurationMS, SourceID: item.SourceID, Position: item.Position, Format: item.Format, StartMS: item.StartMS, EndMS: item.EndMS}
	result, err := pipeline.Process(runCtx, parent.URL, workspace, request, func(stage string, percent int) error {
		if stage == lastStage && percent <= lastProgress {
			return nil
		}
		changed, err := db.Table("media_items").WhereEq("id", item.ID).WhereEq("run_id", item.RunID).WhereIn("status", []string{models.Downloading, models.Converting}).Update(runCtx, db.Values{"status": stage, "progress": percent, "updated_at": date.Now(ctx)})
		if err != nil {
			cancel(err)
			return err
		}
		if changed == 0 {
			cancel(context.Canceled)
			return context.Canceled
		}
		lastStage, lastProgress = stage, percent
		return nil
	})
	if err == nil {
		err = files.Publish(runCtx, key, "result."+item.Format)
	}
	cleanup, stop := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer stop()
	if err != nil {
		if cause := context.Cause(runCtx); cause != nil {
			err = cause
		}
		current, readErr := model.Find[models.MediaItem](cleanup, item.ID)
		if readErr == nil && (current.Status == models.Cancelled || current.RunID != item.RunID) {
			return RefreshDownload(cleanup, item.DownloadID)
		}
		if updateErr := FailMediaItem(cleanup, item.ID, item.RunID, err); updateErr != nil {
			return errors.Join(err, updateErr)
		}
		return err
	}
	changed, err := db.Table("media_items").WhereEq("id", item.ID).WhereEq("run_id", item.RunID).WhereIn("status", []string{models.Downloading, models.Converting}).Update(ctx, db.Values{"status": models.Ready, "progress": 100, "bytes": result.Bytes, "width": result.Width, "height": result.Height, "duration_ms": result.DurationMS, "end_ms": result.EndMS, "updated_at": date.Now(ctx)})
	keep = err == nil && changed == 1
	if err != nil {
		return err
	}
	if keep {
		slog.InfoContext(ctx, "media ready", "item_id", item.ID, "run_id", item.RunID, "processing_ms", time.Since(started).Milliseconds(), "submission_to_ready_ms", max(0, date.Now(ctx).Sub(parent.CreatedAt).Milliseconds()))
	}
	return RefreshDownload(cleanup, item.DownloadID)
}

func FailMediaItem(ctx context.Context, id, runID string, cause error) error {
	item, err := model.Find[models.MediaItem](ctx, id)
	if err != nil {
		return err
	}
	if _, err := db.Table("media_items").WhereEq("id", id).WhereEq("run_id", runID).WhereIn("status", models.ActiveItemStates).Update(ctx, db.Values{"status": models.Failed, "failure": failureMessage(cause), "updated_at": date.Now(ctx)}); err != nil {
		return err
	}
	return RefreshDownload(ctx, item.DownloadID)
}

func CancelMediaItem(ctx context.Context, item models.MediaItem) error {
	if _, err := db.Table("media_items").WhereEq("id", item.ID).WhereIn("status", models.ActiveItemStates).Update(ctx, db.Values{"status": models.Cancelled, "updated_at": date.Now(ctx)}); err != nil {
		return err
	}
	return RefreshDownload(ctx, item.DownloadID)
}

func watchInspection(ctx context.Context, cancel context.CancelFunc, id string, done chan<- struct{}) {
	defer close(done)
	ticker := time.NewTicker(500 * time.Millisecond)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			parent, err := model.Find[models.Download](ctx, id)
			if err != nil || parent.Status != models.Inspecting {
				cancel()
				return
			}
		}
	}
}

func watchMediaItem(ctx context.Context, cancel context.CancelCauseFunc, item models.MediaItem, files artifacts.Store, done chan<- struct{}) {
	defer close(done)
	ticker := time.NewTicker(500 * time.Millisecond)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			current, err := model.Query[models.MediaItem]().Select("id", "run_id", "status").WhereEq("id", item.ID).First[models.MediaItem](ctx)
			if err != nil {
				cancel(err)
				return
			}
			parent, err := model.Query[models.Download]().Select("id", "status", "expires_at").WhereEq("id", item.DownloadID).First[models.Download](ctx)
			if err != nil {
				cancel(err)
				return
			}
			if (current.RunID != item.RunID || (current.Status != models.Downloading && current.Status != models.Converting)) || parent.Status == models.Cancelled || !parent.ExpiresAt.After(date.Now(ctx)) {
				cancel(context.Canceled)
				return
			}
			size, err := files.Usage(ctx, ItemKey(item))
			if err == nil && size > media.WorkingBytes {
				err = &media.Failure{Message: "This item exceeds the processing size limit."}
			}

			if err != nil {
				cancel(err)
				return
			}
		}
	}
}
