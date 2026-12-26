package feature_test

import (
	"archive/zip"
	"bytes"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"testing"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/processtest"
	"go.laravel.com/queuetest"

	"app/actions"
	"app/database/factories"
	"app/jobs"
	"app/models"
	"app/services"
	"app/tests"
)

func submitPost(t *testing.T, client *laraveltest.Client) models.Download {
	t.Helper()
	response := client.Post("/downloads", url.Values{"url": {"https://twitter.com/example/status/123?s=20"}, "authorized": {"true"}})
	parent, err := model.Query[models.Download]().Latest().First(client.Context())
	if err != nil {
		t.Fatal(err)
	}
	response.AssertRedirect("/downloads/" + parent.ID)
	return parent
}

func TestSubmittingAPostQueuesAnAuthorisedPrivateInspection(t *testing.T) {
	client := tests.New(t)
	queued := queuetest.New(client)
	parent := submitPost(t, client)
	client.AssertDatabaseHas("downloads", db.Values{"id": parent.ID, "url": "https://x.com/i/status/123", "authorized": true, "status": models.Queued})
	queued.AssertPushed(func(job queuetest.Job[jobs.ProcessDownload]) bool {
		return job.Job.DownloadID == parent.ID && job.Queue == "inspections" && !job.Job.EnqueuedAt.IsZero()
	})
	client.Get("/downloads/" + parent.ID).AssertOK().AssertInertia("Downloads/Create")
	other := client.NewBrowser()
	other.Get("/downloads/" + parent.ID).AssertNotFound()
	other.Delete("/downloads/" + parent.ID).AssertNotFound()
}

func TestUntrustedURLsAndMissingAuthorisationDoNotCreateJobs(t *testing.T) {
	client := tests.New(t)
	queued := queuetest.New(client)
	client.PostJSON("/downloads", map[string]any{"url": "https://x.com.evil.test/example/status/123", "authorized": true}).AssertUnprocessable().AssertInvalid("url")
	client.PostJSON("/downloads", map[string]any{"url": "https://x.com/example/status/123", "authorized": false}).AssertUnprocessable().AssertInvalid("authorized")
	client.AssertDatabaseCount("downloads", 0)
	queued.AssertNothingPushed()
}

func TestSessionsHaveABoundedNumberOfOpenPosts(t *testing.T) {
	client := tests.New(t)
	queuetest.New(client)
	for range 3 {
		submitPost(t, client)
	}
	client.PostJSON("/downloads", map[string]any{"url": "https://x.com/example/status/123", "authorized": true}).AssertUnprocessable().AssertInvalid("url")
	client.AssertDatabaseCount("downloads", 3)
}

func TestInspectionListsAllItemsBeforeAnyMediaIsDownloaded(t *testing.T) {
	client := tests.New(t)
	queuetest.New(client)
	parent := submitPost(t, client)
	processes := processtest.New(client).Respond("*", processtest.Result{Output: twoMediaMetadata}).PreventStrayProcesses()
	client.Attempt(jobs.ProcessDownload{DownloadID: parent.ID}).AssertSucceeded()
	client.AssertDatabaseHas("downloads", db.Values{"id": parent.ID, "status": models.Selecting})
	client.AssertDatabaseCount("media_items", 2)
	for _, cmd := range processes.Ran() {
		found := false
		for _, arg := range cmd.Args {
			if arg == "--skip-download" {
				found = true
			}
		}
		if !found {
			t.Fatalf("inspection downloaded media: %s", cmd.String())
		}
	}
	client.Get("/downloads/" + parent.ID).AssertOK().AssertInertia("Downloads/Create")
}

func TestSelectionsRejectForeignItemsDuplicateIDsAndInvalidTrims(t *testing.T) {
	client := tests.New(t)
	queuetest.New(client)
	parent := submitPost(t, client)
	if err := model.Update(client.Context(), &parent, db.Values{"status": models.Selecting}); err != nil {
		t.Fatal(err)
	}
	item := client.Create(factories.MediaItemFor(parent))
	if err := model.Update(client.Context(), &item, db.Values{"status": models.Available, "selected": false}); err != nil {
		t.Fatal(err)
	}
	path := "/downloads/" + parent.ID + "/selections"
	choice := map[string]any{"id": item.ID, "format": "gif", "start_ms": 0, "end_ms": 31000}
	client.PostJSON(path, map[string]any{"items": []any{choice}}).AssertUnprocessable().AssertInvalid("items")
	choice["end_ms"] = 10000
	client.PostJSON(path, map[string]any{"items": []any{choice, choice}}).AssertUnprocessable().AssertInvalid("items")
	client.NewBrowser().PostJSON(path, map[string]any{"items": []any{choice}}).AssertNotFound()
	client.AssertDatabaseHas("media_items", db.Values{"id": item.ID, "status": models.Available})
}

func TestSelectedItemsReceiveIndependentQueuedJobs(t *testing.T) {
	client := tests.New(t)
	queued := queuetest.New(client)
	parent := submitPost(t, client)
	processtest.New(client).Respond("*", processtest.Result{Output: twoMediaMetadata})
	client.Attempt(jobs.ProcessDownload{DownloadID: parent.ID}).AssertSucceeded()
	items, err := model.Query[models.MediaItem]().WhereEq("download_id", parent.ID).OrderBy("position").Get(client.Context())
	if err != nil {
		t.Fatal(err)
	}
	client.PostJSON("/downloads/"+parent.ID+"/selections", map[string]any{"items": []any{
		map[string]any{"id": items[0].ID, "format": "mp4", "start_ms": 0, "end_ms": 0},
		map[string]any{"id": items[1].ID, "format": "gif", "start_ms": 1000, "end_ms": 6000},
	}}).AssertRedirect("/downloads/" + parent.ID)
	for _, item := range items {
		queued.AssertPushed(func(job queuetest.Job[jobs.ProcessMediaItem]) bool {
			return job.Job.ItemID == item.ID && job.Job.RunID != ""
		})
	}
	client.AssertDatabaseHas("downloads", db.Values{"id": parent.ID, "status": models.Processing})
}

func TestIndividualFilesAndZipRequireTheOriginatingSession(t *testing.T) {
	client := tests.New(t)
	queuetest.New(client)
	parent := submitPost(t, client)
	item := client.Create(factories.MediaItemFor(parent))
	if err := model.Update(client.Context(), &item, db.Values{"status": models.Ready, "bytes": 8}); err != nil {
		t.Fatal(err)
	}
	dir := artifactDirectory(t, client, item)
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = services.From(client.Context()).Files.RemoveDownload(client.Context(), parent.ID) })
	if err := os.WriteFile(filepath.Join(dir, "result.mp4"), []byte("test mp4"), 0600); err != nil {
		t.Fatal(err)
	}
	path := "/media/" + item.ID + "/file"
	preview := client.Get(path).AssertOK().AssertHeader("Cache-Control", "private, no-cache, must-revalidate")
	etag := preview.Header.Get("ETag")
	if etag == "" {
		t.Fatal("missing cache validator")
	}
	client.WithHeader("If-None-Match", etag).Get(path).AssertStatus(304).AssertDontSee("test mp4")
	client.NewBrowser().WithHeader("If-None-Match", etag).Get(path).AssertNotFound()
	client.Get(path + "?save=true").AssertOK()
	client.NewBrowser().Get(path).AssertNotFound()
	archivePath := "/downloads/" + parent.ID + "/archive"
	client.NewBrowser().Get(archivePath).AssertNotFound()
	response := client.Get(archivePath).AssertOK()
	archive, err := zip.NewReader(bytes.NewReader([]byte(response.Body)), int64(len(response.Body)))
	if err != nil {
		t.Fatal(err)
	}
	if len(archive.File) != 2 || archive.File[0].Name != "media-01.mp4" {
		t.Fatalf("unexpected archive: %+v", archive.File)
	}
	file, err := archive.File[0].Open()
	if err != nil {
		t.Fatal(err)
	}
	data, err := io.ReadAll(file)
	_ = file.Close()
	if err != nil || string(data) != "test mp4" {
		t.Fatalf("unexpected archive data: %q, %v", data, err)
	}
	client.Get("/media/not-a-uuid/file").AssertNotFound()
	client.Travel(25 * time.Hour)
	client.WithHeader("If-None-Match", etag).Get(path).AssertNotFound()
	client.Get(path).AssertNotFound()
	if err := actions.PruneDownloads(client.Context(), services.From(client.Context()).Files); err != nil {
		t.Fatal(err)
	}
	client.AssertDatabaseMissing("downloads", db.Values{"id": parent.ID})
	client.AssertDatabaseMissing("media_items", db.Values{"id": item.ID})
	if _, err := os.Stat(dir); !os.IsNotExist(err) {
		t.Fatalf("expired artifacts remain: %v", err)
	}
}

func TestBatchCancellationPreservesReadyFiles(t *testing.T) {
	client := tests.New(t)
	queuetest.New(client)
	parent := submitPost(t, client)
	first := client.Create(factories.MediaItemFor(parent))
	if err := model.Update(client.Context(), &first, db.Values{"status": models.Ready}); err != nil {
		t.Fatal(err)
	}
	second := models.MediaItem{ID: "9ab1d81a-5908-449c-a09b-a9abb80945e5", RunID: "second", DownloadID: parent.ID, SourceID: "1002", Position: 2, Format: "gif", Selected: true, Status: models.Queued}
	if err := model.Create(client.Context(), &second); err != nil {
		t.Fatal(err)
	}
	client.Delete("/downloads/" + parent.ID).AssertRedirect("/downloads/" + parent.ID)
	client.AssertDatabaseHas("media_items", db.Values{"id": first.ID, "status": models.Ready})
	client.AssertDatabaseHas("media_items", db.Values{"id": second.ID, "status": models.Cancelled})
}

func artifactDirectory(t *testing.T, client *laraveltest.Client, item models.MediaItem) string {
	t.Helper()
	workspace, err := services.From(client.Context()).Files.Prepare(client.Context(), actions.ItemKey(item))
	if err != nil {
		t.Fatal(err)
	}
	return filepath.Dir(workspace.Path("result.mp4"))
}
