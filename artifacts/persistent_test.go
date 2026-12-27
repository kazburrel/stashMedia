package artifacts_test

import (
	"archive/zip"
	"bytes"
	"io"
	"os"
	"path/filepath"
	"testing"
	"time"

	"go.laravel.com/date"

	"go.laravel.com/laraveltest"
	"go.laravel.com/storage"

	"app/artifacts"
	"app/bootstrap"
	"app/downloads"
	"app/models"
)

func TestPersistentArtifactsStreamPublishAndRemoveScratch(t *testing.T) {
	client := laraveltest.New(t, bootstrap.Options(), laraveltest.Env(map[string]string{"APP_ENV": "testing", "SESSION_DRIVER": "memory", "CACHE_STORE": "memory", "RECAPTCHA_ENABLED": "false", "OTEL_SDK_DISABLED": "true"}), laraveltest.FakeDisk("local"))
	store := &artifacts.Persistent{Scratch: &artifacts.Local{Root: t.TempDir()}, Disk: "local"}
	old, err := store.Scratch.Prepare(client.Context(), artifacts.Key{DownloadID: "old", ItemID: "item", RunID: "attempt"})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(old.Path("source.mp4"), []byte("abandoned"), 0600); err != nil {
		t.Fatal(err)
	}
	stale := date.Now(client.Context()).Add(-20 * time.Minute)
	if err := os.Chtimes(filepath.Dir(old.Path("source.mp4")), stale, stale); err != nil {
		t.Fatal(err)
	}
	key := artifacts.Key{DownloadID: "post", ItemID: "item", RunID: "attempt"}
	workspace, err := store.Prepare(client.Context(), key)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(old.Path("source.mp4")); !os.IsNotExist(err) {
		t.Fatal("abandoned worker scratch was not removed")
	}
	if err := os.WriteFile(workspace.Path("result.mp4"), []byte("test mp4"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := store.Publish(client.Context(), key, "result.mp4"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(workspace.Path("result.mp4")); !os.IsNotExist(err) {
		t.Fatal("scratch bytes remain after publishing")
	}
	file, err := store.Open(client.Context(), key, "result.mp4")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := file.Content.Seek(5, io.SeekStart); err != nil {
		t.Fatal(err)
	}
	data, err := io.ReadAll(file.Content)
	file.Content.Close()
	if err != nil || string(data) != "mp4" || file.Size != 8 {
		t.Fatal("published artifact is not seekable")
	}
	var archive bytes.Buffer
	bundle := downloads.Archive{Files: store, Items: []models.MediaItem{{DownloadID: key.DownloadID, ID: key.ItemID, RunID: key.RunID, Format: "mp4", Position: 1}}}
	if err := bundle.Write(client.Context(), &archive); err != nil {
		t.Fatal(err)
	}
	zipped, err := zip.NewReader(bytes.NewReader(archive.Bytes()), int64(archive.Len()))
	if err != nil || len(zipped.File) != 2 {
		t.Fatal("persistent bulk archive failed", err)
	}
	if err := store.RemoveDownload(client.Context(), key.DownloadID); err != nil {
		t.Fatal(err)
	}
	if exists, err := storage.Use("local").Exists(client.Context(), "downloads/post/item/attempt/result.mp4"); err != nil || exists {
		t.Fatal("expiry did not delete persistent artifact")
	}
	if _, err := store.Open(client.Context(), artifacts.Key{DownloadID: "../other", ItemID: "item", RunID: "attempt"}, "result.mp4"); err == nil {
		t.Fatal("invalid object key was accepted")
	}
}
