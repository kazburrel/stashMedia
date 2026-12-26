package downloads

import (
	"archive/zip"
	"bytes"
	"context"
	"io"
	"strings"
	"testing"

	"app/artifacts"
	"app/models"
)

type memoryReader struct{}
type memoryContent struct{ *bytes.Reader }

func (*memoryContent) Close() error { return nil }
func (memoryReader) Open(ctx context.Context, key artifacts.Key, name string) (artifacts.File, error) {
	if err := ctx.Err(); err != nil {
		return artifacts.File{}, err
	}
	return artifacts.File{Name: name, Size: 4, Content: &memoryContent{bytes.NewReader([]byte("data"))}}, nil
}

func TestArchiveWorksWithAReplaceableReaderAndNoHTTPFramework(t *testing.T) {
	plan := Archive{SourceURL: "https://x.com/i/status/123", Files: memoryReader{}, Items: []models.MediaItem{{ID: "item", DownloadID: "post", RunID: "run", Position: 2, Format: "mp4"}}, Excluded: []string{"Media 1: failed"}}
	var output bytes.Buffer
	if err := plan.Write(t.Context(), &output); err != nil {
		t.Fatal(err)
	}
	archive, err := zip.NewReader(bytes.NewReader(output.Bytes()), int64(output.Len()))
	if err != nil {
		t.Fatal(err)
	}
	if len(archive.File) != 2 || archive.File[0].Name != "media-02.mp4" || archive.File[1].Name != "README.txt" {
		t.Fatal("unexpected archive entries")
	}
	reader, err := archive.File[1].Open()
	if err != nil {
		t.Fatal(err)
	}
	manifest, err := io.ReadAll(reader)
	_ = reader.Close()
	if err != nil || !strings.Contains(string(manifest), "Media 1: failed") {
		t.Fatalf("missing partial-failure information: %q, %v", manifest, err)
	}
}

func TestArchiveStopsWhenTheRequestIsCancelled(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	plan := Archive{Files: memoryReader{}, Items: []models.MediaItem{{ID: "item", Position: 1, Format: "mp4"}}}
	if err := plan.Write(ctx, io.Discard); err != context.Canceled {
		t.Fatalf("expected cancellation, got %v", err)
	}
}
