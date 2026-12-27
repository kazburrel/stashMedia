package actions

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"go.laravel.com/cache"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/artifacts"
	"app/media"
	"app/models"
)

var ErrBusy = errors.New("The queue is full. Please try again shortly.")
var ErrTooMany = errors.New("You already have three open posts. Finish or cancel one first.")
var ErrStorageFull = errors.New("Server storage is temporarily full. Please try again later.")

type InputError struct{ Message string }

func (e *InputError) Error() string { return e.Message }

func CreateDownload(ctx context.Context, owner, url string, authorized bool) (models.Download, error) {
	if !authorized {
		return models.Download{}, &InputError{"Confirm that you own this media or have permission to download it."}
	}
	ctx, stop := context.WithTimeout(ctx, 5*time.Second)
	defer stop()
	var download models.Download
	err := cache.Lock("downloads:admission", 10*time.Second).BlockRun(ctx, 2*time.Second, func(ctx context.Context) error {
		count, err := model.Query[models.Download]().WhereIn("status", models.ActiveDownloadStates).WhereGt("expires_at", date.Now(ctx)).Count(ctx)
		if err != nil {
			return err
		}
		if count >= 20 {
			return ErrBusy
		}
		count, err = model.Query[models.Download]().WhereEq("owner", owner).WhereIn("status", models.ActiveDownloadStates).WhereGt("expires_at", date.Now(ctx)).Count(ctx)
		if err != nil {
			return err
		}
		if count >= 3 {
			return ErrTooMany
		}
		download = models.Download{ID: uuid.NewString(), Owner: owner, URL: url, Authorized: authorized, Status: models.Queued, ExpiresAt: date.Now(ctx).Add(24 * time.Hour)}
		return model.Create(ctx, &download)
	})
	return download, err
}

func ItemKey(item models.MediaItem) artifacts.Key {
	return artifacts.Key{DownloadID: item.DownloadID, ItemID: item.ID, RunID: item.RunID}
}

func InspectDownload(ctx context.Context, download models.Download, inspector media.Inspector) error {
	if !download.Authorized {
		return &InputError{"Authorisation must be confirmed before inspection."}
	}
	changed, err := db.Table("downloads").WhereEq("id", download.ID).WhereEq("status", models.Queued).Update(ctx, db.Values{"status": models.Inspecting, "updated_at": date.Now(ctx)})
	if err != nil || changed == 0 {
		return err
	}
	runCtx, cancel := context.WithCancel(ctx)
	done := make(chan struct{})
	go watchInspection(runCtx, cancel, download.ID, done)
	defer func() { cancel(); <-done }()
	entries, err := inspector.Inspect(runCtx, download.URL)
	if err != nil {
		return err
	}
	return db.Transaction(ctx, func(ctx context.Context) error {
		parent, err := model.Query[models.Download]().WhereEq("id", download.ID).LockForUpdate().First(ctx)
		if err != nil {
			return err
		}
		if parent.Status != models.Inspecting {
			return nil
		}
		for _, entry := range entries {
			options, _ := json.Marshal(entry.Qualities)
			item := models.MediaItem{Quality: "original", GIFPreset: "balanced", QualityOptions: string(options), Metadata: entry.Metadata, ID: uuid.NewString(), DownloadID: download.ID, SourceID: entry.SourceID, Position: entry.Position, Title: entry.Title, Thumbnail: entry.Thumbnail, Kind: entry.Kind, DurationMS: entry.DurationMS, Format: "mp4", Status: models.Available}
			if err := model.Create(ctx, &item); err != nil {
				return err
			}
		}
		return model.Update(ctx, &parent, db.Values{"status": models.Selecting, "failure": ""})
	})
}

func FailDownload(ctx context.Context, id string, cause error) error {
	_, err := db.Table("downloads").WhereEq("id", id).WhereIn("status", []string{models.Queued, models.Inspecting}).Update(ctx, db.Values{"status": models.Failed, "failure": failureMessage(cause), "updated_at": date.Now(ctx)})
	return err
}

type Selection struct {
	Quality   string `json:"quality"`
	GIFPreset string `json:"gif_preset"`
	ID        string `json:"id"`
	Format    string `json:"format"`
	StartMS   int64  `json:"start_ms"`
	EndMS     int64  `json:"end_ms"`
}

func SelectMedia(ctx context.Context, download models.Download, selection []Selection) ([]models.MediaItem, error) {
	ctx, stop := context.WithTimeout(ctx, 5*time.Second)
	defer stop()
	if len(selection) == 0 || len(selection) > media.MaxItems {
		return nil, &InputError{"Select between one and eight media items."}
	}
	var selected []models.MediaItem
	err := cache.Lock("downloads:admission", 10*time.Second).BlockRun(ctx, 2*time.Second, func(ctx context.Context) error {
		active, err := model.Query[models.MediaItem]().WhereIn("status", models.ActiveItemStates).Count(ctx)
		if err != nil {
			return err
		}
		if active+len(selection) > 20 {
			return ErrBusy
		}
		bytes, err := db.Table("media_items").Sum[int64](ctx, "bytes")
		if err != nil {
			return err
		}
		legacyMP4, err := db.Table("downloads").Sum[int64](ctx, "mp4_bytes")
		if err != nil {
			return err
		}
		legacyGIF, err := db.Table("downloads").Sum[int64](ctx, "gif_bytes")
		if err != nil {
			return err
		}
		if bytes+legacyMP4+legacyGIF+int64(active+len(selection))*media.WorkingBytes > 2<<30 {
			return ErrStorageFull
		}
		return db.Transaction(ctx, func(ctx context.Context) error {
			parent, err := model.Query[models.Download]().WhereEq("id", download.ID).LockForUpdate().First(ctx)
			if err != nil {
				return err
			}
			if !parent.Authorized || parent.Status == models.Queued || parent.Status == models.Inspecting || !parent.ExpiresAt.After(date.Now(ctx)) {
				return &InputError{"Inspect this post again before selecting media."}
			}
			seen := map[string]bool{}
			for _, choice := range selection {
				if _, err := uuid.Parse(choice.ID); err != nil || seen[choice.ID] {
					return &InputError{"Choose each media item only once."}
				}
				seen[choice.ID] = true
				item, err := model.Query[models.MediaItem]().WhereEq("id", choice.ID).WhereEq("download_id", parent.ID).First(ctx)
				if err != nil {
					return err
				}
				if item.Status != models.Available && item.Status != models.Failed && item.Status != models.Cancelled {
					return &InputError{"Only unprocessed, failed or cancelled items can be submitted."}
				}
				quality, preset := choice.Quality, choice.GIFPreset
				if quality == "" {
					quality = "original"
				}
				if preset == "" {
					preset = "balanced"
				}
				request := media.Request{Quality: quality, GIFPreset: preset, Format: choice.Format, StartMS: choice.StartMS, EndMS: choice.EndMS}
				if err := request.Validate(item.DurationMS); err != nil {
					return &InputError{err.Error()}
				}
				if choice.Format == "mp4" && item.Metadata != "" {
					if _, err := media.PlanQuality(item.Metadata, quality); err != nil {
						return &InputError{err.Error()}
					}
				}
				if err := model.Update(ctx, &item, db.Values{"quality": quality, "gif_preset": preset, "width": 0, "height": 0, "run_id": uuid.NewString(), "selected": true, "format": choice.Format, "start_ms": choice.StartMS, "end_ms": choice.EndMS, "status": models.Queued, "progress": 0, "failure": "", "bytes": 0}); err != nil {
					return err
				}
				selected = append(selected, item)
			}
			return model.Update(ctx, &parent, db.Values{"status": models.Processing, "failure": ""})
		})
	})
	return selected, err
}

func CancelDownload(ctx context.Context, download models.Download) error {
	return db.Transaction(ctx, func(ctx context.Context) error {
		parent, err := model.Query[models.Download]().WhereEq("id", download.ID).LockForUpdate().First(ctx)
		if err != nil {
			return err
		}
		if parent.Status == models.Ready || parent.Status == models.Partial {
			return nil
		}
		if err := model.Update(ctx, &parent, db.Values{"status": models.Cancelled}); err != nil {
			return err
		}
		_, err = db.Table("media_items").WhereEq("download_id", parent.ID).WhereIn("status", models.ActiveItemStates).Update(ctx, db.Values{"status": models.Cancelled, "updated_at": date.Now(ctx)})
		return err
	})
}

func RefreshDownload(ctx context.Context, id string) error {
	return db.Transaction(ctx, func(ctx context.Context) error {
		parent, err := model.Query[models.Download]().WhereEq("id", id).LockForUpdate().First(ctx)
		if err != nil {
			return err
		}
		if parent.Status == models.Cancelled {
			return nil
		}
		items, err := model.Query[models.MediaItem]().Select("id", "status").WhereEq("download_id", id).WhereEq("selected", true).Get[models.MediaItem](ctx)
		if err != nil {
			return err
		}
		if len(items) == 0 {
			return nil
		}
		ready, cancelled, pending := 0, 0, false
		for _, item := range items {
			if item.Status == models.Ready {
				ready++
			}
			if item.Status == models.Cancelled {
				cancelled++
			}
			if item.Status == models.Queued || item.Status == models.Downloading || item.Status == models.Converting {
				pending = true
			}
		}
		status := models.Failed
		if pending {
			status = models.Processing
		} else if ready == len(items) {
			status = models.Ready
		} else if ready > 0 {
			status = models.Partial
		} else if cancelled == len(items) {
			status = models.Cancelled
		}
		return model.Update(ctx, &parent, db.Values{"status": status})
	})
}

func PruneDownloads(ctx context.Context, files artifacts.Store) error {
	stale := date.Now(ctx).Add(-15 * time.Minute)
	if _, err := db.Table("downloads").WhereIn("status", []string{models.Queued, models.Inspecting}).WhereLt("updated_at", stale).Update(ctx, db.Values{"status": models.Failed, "failure": "Inspection was interrupted. Please submit the post again.", "updated_at": date.Now(ctx)}); err != nil {
		return err
	}
	interrupted, err := model.Query[models.MediaItem]().WhereIn("status", models.ActiveItemStates).WhereLt("updated_at", stale).Limit(500).Get(ctx)
	if err != nil {
		return err
	}
	for _, item := range interrupted {
		if err := FailMediaItem(ctx, item.ID, item.RunID, errors.New("interrupted")); err != nil {
			return err
		}
	}
	abandoned, err := model.Query[models.MediaItem]().WhereIn("status", []string{models.Failed, models.Cancelled}).WhereLt("updated_at", date.Now(ctx).Add(-5*time.Minute)).Limit(500).Get(ctx)
	if err != nil {
		return err
	}
	for _, item := range abandoned {
		if err := files.Remove(ctx, ItemKey(item)); err != nil {
			return err
		}
	}
	downloads, err := model.Query[models.Download]().WhereLt("expires_at", date.Now(ctx)).Limit(500).Get(ctx)
	if err != nil {
		return err
	}
	for _, download := range downloads {
		if err := files.RemoveDownload(ctx, download.ID); err != nil {
			return fmt.Errorf("remove expired download: %w", err)
		}
		if err := model.Delete(ctx, &download); err != nil {
			return err
		}
	}
	_, err = db.Table("misuse_reports").WhereLt("created_at", date.Now(ctx).Add(-30*24*time.Hour)).Delete(ctx)
	return err
}

func failureMessage(cause error) string {
	var failure *media.Failure
	if errors.As(cause, &failure) {
		return failure.Message
	}
	if errors.Is(cause, context.DeadlineExceeded) {
		return "Processing took too long. Try a smaller source or shorter clip."
	}
	return "Processing failed. Please retry this item or inspect the post again."
}
