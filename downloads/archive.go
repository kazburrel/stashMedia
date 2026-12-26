package downloads

import (
	"archive/zip"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"strings"

	"github.com/google/uuid"
	"go.laravel.com/model"

	"app/actions"
	"app/artifacts"
	"app/media"
	"app/models"
)

var ErrInvalidSelection = errors.New("invalid archive selection")
var ErrPending = errors.New("selected items are still processing")
var ErrUnavailable = errors.New("the requested file is unavailable")

type Archiver struct{ Files artifacts.Reader }
type Archive struct {
	Name      string
	SourceURL string
	Items     []models.MediaItem
	Excluded  []string
	Files     artifacts.Reader
}

func (s *Archiver) Prepare(ctx context.Context, download models.Download, ids []string) (Archive, error) {
	archive := Archive{Name: "stashmedia-" + download.ID + ".zip", SourceURL: download.URL, Files: s.Files}
	if len(ids) > media.MaxItems {
		return archive, ErrInvalidSelection
	}
	seen := map[string]bool{}
	for _, id := range ids {
		if _, err := uuid.Parse(id); err != nil || seen[id] {
			return archive, ErrInvalidSelection
		}
		seen[id] = true
	}
	query := model.Query[models.MediaItem]().Select("id", "download_id", "run_id", "position", "format", "status").WhereEq("download_id", download.ID).WhereEq("selected", true)
	if len(ids) > 0 {
		query = query.WhereIn("id", ids)
	}
	items, err := query.OrderBy("position").Get[models.MediaItem](ctx)
	if err != nil {
		return archive, err
	}
	if len(ids) > 0 && len(items) != len(ids) {
		return archive, ErrUnavailable
	}
	for _, item := range items {
		if item.Status == models.Queued || item.Status == models.Downloading || item.Status == models.Converting {
			return archive, ErrPending
		}
		if item.Status != models.Ready {
			archive.Excluded = append(archive.Excluded, fmt.Sprintf("Media %d: %s", item.Position, item.Status))
			continue
		}
		if item.Format != "mp4" && item.Format != "gif" {
			return archive, ErrUnavailable
		}
		file, err := s.Files.Open(ctx, actions.ItemKey(item), "result."+item.Format)
		if errors.Is(err, fs.ErrNotExist) {
			return archive, ErrUnavailable
		}
		if err != nil {
			return archive, err
		}
		if err := file.Content.Close(); err != nil {
			return archive, err
		}
		archive.Items = append(archive.Items, item)
	}
	if len(archive.Items) == 0 {
		return archive, ErrUnavailable
	}
	return archive, nil
}

func (a Archive) Write(ctx context.Context, output io.Writer) error {
	archive := zip.NewWriter(output)
	for _, item := range a.Items {
		file, err := a.Files.Open(ctx, actions.ItemKey(item), "result."+item.Format)
		if err != nil {
			return err
		}
		entry, err := archive.CreateHeader(&zip.FileHeader{Name: fmt.Sprintf("media-%02d.%s", item.Position, item.Format), Method: zip.Store})
		if err == nil {
			_, err = io.Copy(entry, contextReader{ctx, file.Content})
		}
		closeErr := file.Content.Close()
		if err != nil {
			return err
		}
		if closeErr != nil {
			return closeErr
		}
	}
	note := "StashMedia export. Download only content you own or have permission to save.\nSource: " + a.SourceURL + "\n"
	if len(a.Excluded) > 0 {
		note += "Not included:\n" + strings.Join(a.Excluded, "\n") + "\n"
	}
	manifest, err := archive.Create("README.txt")
	if err != nil {
		return err
	}
	if _, err := io.WriteString(manifest, note); err != nil {
		return err
	}
	return archive.Close()
}

type contextReader struct {
	ctx    context.Context
	reader io.Reader
}

func (r contextReader) Read(p []byte) (int, error) {
	if err := r.ctx.Err(); err != nil {
		return 0, err
	}
	return r.reader.Read(p)
}
