package artifacts

import (
	"errors"
	"io"
	"io/fs"
	"os"
	"testing"
)

func TestLocalStoreManagesPrivateAttemptFiles(t *testing.T) {
	store := &Local{Root: t.TempDir()}
	key := Key{DownloadID: "post", ItemID: "item", RunID: "first"}
	work, err := store.Prepare(t.Context(), key)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(work.Path("result.mp4"), []byte("test mp4"), 0600); err != nil {
		t.Fatal(err)
	}
	file, err := store.Open(t.Context(), key, "result.mp4")
	if err != nil {
		t.Fatal(err)
	}
	data, err := io.ReadAll(file.Content)
	_ = file.Content.Close()
	if err != nil || string(data) != "test mp4" {
		t.Fatalf("unexpected data: %q, %v", data, err)
	}
	size, err := store.Usage(t.Context(), key)
	if err != nil || size != 8 {
		t.Fatalf("unexpected usage: %d, %v", size, err)
	}
	if err := store.Remove(t.Context(), key); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Open(t.Context(), key, "result.mp4"); !errors.Is(err, fs.ErrNotExist) {
		t.Fatal("removed file is still readable")
	}
}

func TestKeysAndNamesCannotEscapeStorage(t *testing.T) {
	store := &Local{Root: t.TempDir()}
	for _, key := range []Key{{DownloadID: "../private"}, {DownloadID: "ok", ItemID: "../../private", RunID: "run"}, {DownloadID: "ok", ItemID: "item", RunID: "/etc"}} {
		if _, err := store.Prepare(t.Context(), key); err == nil {
			t.Fatalf("accepted unsafe key: %+v", key)
		}
	}
	key := Key{DownloadID: "post", ItemID: "item", RunID: "run"}
	work, err := store.Prepare(t.Context(), key)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.Open(t.Context(), key, "../../.env"); err == nil {
		t.Fatal("accepted an arbitrary filename")
	}
	if err := os.Symlink("/etc/passwd", work.Path("result.mp4")); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Open(t.Context(), key, "result.mp4"); err == nil {
		t.Fatal("served a symbolic link")
	}
}

func TestCleaningAnOldAttemptPreservesTheNewAttempt(t *testing.T) {
	store := &Local{Root: t.TempDir()}
	old := Key{DownloadID: "post", ItemID: "item", RunID: "old"}
	newer := Key{DownloadID: "post", ItemID: "item", RunID: "new"}
	if _, err := store.Prepare(t.Context(), old); err != nil {
		t.Fatal(err)
	}
	work, err := store.Prepare(t.Context(), newer)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(work.Path("result.mp4"), []byte("new"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := store.Remove(t.Context(), old); err != nil {
		t.Fatal(err)
	}
	file, err := store.Open(t.Context(), newer, "result.mp4")
	if err != nil {
		t.Fatal(err)
	}
	_ = file.Content.Close()
}
