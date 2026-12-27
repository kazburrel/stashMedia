package artifacts

import (
	"context"
	"io"
	"time"

	"app/media"
)

type Key struct{ DownloadID, ItemID, RunID string }
type File struct {
	Name     string
	Size     int64
	Modified time.Time
	Content  io.ReadSeekCloser
}
type Reader interface {
	Open(context.Context, Key, string) (File, error)
}

type Store interface {
	Reader
	Prepare(context.Context, Key) (media.Workspace, error)
	Publish(context.Context, Key, string) error
	Remove(context.Context, Key) error
	RemoveDownload(context.Context, string) error
	Usage(context.Context, Key) (int64, error)
}
