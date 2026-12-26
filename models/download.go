package models

import (
	"context"
	"time"

	"github.com/google/uuid"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"
)

const (
	Queued      = "queued"
	Downloading = "downloading"
	Converting  = "converting"
	Ready       = "ready"
	Failed      = "failed"
	Cancelled   = "cancelled"
	Inspecting  = "inspecting"
	Selecting   = "selecting"
	Processing  = "processing"
	Partial     = "partial"
	Available   = "available"
)

var ActiveDownloadStates = []string{Queued, Inspecting, Selecting, Processing}
var ActiveItemStates = []string{Queued, Downloading, Converting}

type Download struct {
	model.Model
	ID         string    `json:"id"`
	Owner      string    `json:"-"`
	URL        string    `json:"url"`
	Authorized bool      `json:"-"`
	Status     string    `json:"status"`
	Progress   int       `json:"progress"`
	Failure    string    `json:"failure"`
	MP4Bytes   int64     `json:"mp4_bytes"`
	GIFBytes   int64     `json:"gif_bytes"`
	ExpiresAt  time.Time `json:"expires_at"`
	CreatedAt  time.Time `json:"created_at"`
	UpdatedAt  time.Time `json:"updated_at"`
}

func FindDownload(ctx context.Context, id, owner string) (Download, error) {
	if _, err := uuid.Parse(id); err != nil {
		return Download{}, &db.NotFoundError{}
	}
	return model.Query[Download]().WhereEq("id", id).WhereEq("owner", owner).WhereGt("expires_at", date.Now(ctx)).First(ctx)
}
