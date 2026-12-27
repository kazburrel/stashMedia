package models

import (
	"context"
	"time"

	"github.com/google/uuid"
	"go.laravel.com/db"
	"go.laravel.com/model"
)

type MediaItem struct {
	Quality        string `json:"quality"`
	GIFPreset      string `json:"gif_preset"`
	QualityOptions string `json:"-"`
	Width          int    `json:"width"`
	Height         int    `json:"height"`
	Metadata       string `json:"-"`
	RunID          string `json:"-"`
	model.Model
	ID         string    `json:"id"`
	DownloadID string    `json:"download_id"`
	SourceID   string    `json:"-"`
	Position   int       `json:"position"`
	Title      string    `json:"title"`
	Thumbnail  string    `json:"thumbnail"`
	Kind       string    `json:"kind"`
	DurationMS int64     `json:"duration_ms"`
	Selected   bool      `json:"selected"`
	Format     string    `json:"format"`
	StartMS    int64     `json:"start_ms"`
	EndMS      int64     `json:"end_ms"`
	Status     string    `json:"status"`
	Progress   int       `json:"progress"`
	Failure    string    `json:"failure"`
	Bytes      int64     `json:"bytes"`
	CreatedAt  time.Time `json:"created_at"`
	UpdatedAt  time.Time `json:"updated_at"`
}

func FindMediaItem(ctx context.Context, id, owner string) (MediaItem, Download, error) {
	if _, err := uuid.Parse(id); err != nil {
		return MediaItem{}, Download{}, &db.NotFoundError{}
	}
	item, err := model.Find[MediaItem](ctx, id)
	if err != nil {
		return item, Download{}, err
	}
	download, err := FindDownload(ctx, item.DownloadID, owner)
	return item, download, err
}
