package feature_test

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"go.laravel.com/cache"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/process"
	"go.laravel.com/processtest"

	"app/actions"
	"app/database/factories"
	"app/jobs"
	"app/models"
	"app/services"
	"app/tests"
)

const twoMediaMetadata = `{"entries":[{"id":"1001","title":"Video","duration":60,"formats":[{"url":"https://video.twimg.com/ext_tw_video/1001/a.mp4","vcodec":"avc1"}]},{"id":"1002","title":"GIF","duration":60,"formats":[{"url":"https://video.twimg.com/tweet_video/1002.mp4"}]}]}`

func TestMP4OutputDoesNotRunAnUnnecessaryGIFConversion(t *testing.T) {
	client := tests.New(t)
	parent := client.Create(factories.Download)
	item := client.Create(factories.MediaItemFor(parent))
	t.Cleanup(func() { _ = services.From(client.Context()).Files.RemoveDownload(client.Context(), parent.ID) })
	processes := processtest.New(client).Respond("*", successfulMedia(nil)).PreventStrayProcesses()
	client.Attempt(jobs.ProcessMediaItem{ItemID: item.ID, RunID: item.RunID}).AssertSucceeded()
	client.AssertDatabaseHas("media_items", db.Values{"id": item.ID, "status": models.Ready, "bytes": 8, "progress": 100})
	for _, cmd := range processes.Ran() {
		if filepath.Base(cmd.Program) == "ffmpeg" {
			t.Fatal("MP4 unnecessarily converted to GIF")
		}
	}
}

func TestGIFOutputUsesOnlyTheRequestedTrimAndRemovesSource(t *testing.T) {
	client := tests.New(t)
	parent := client.Create(factories.Download)
	item := client.Create(factories.MediaItemFor(parent))
	if err := model.Update(client.Context(), &item, db.Values{"format": "gif", "start_ms": 1000, "end_ms": 6000}); err != nil {
		t.Fatal(err)
	}
	dir := artifactDirectory(t, client, item)
	t.Cleanup(func() { _ = services.From(client.Context()).Files.RemoveDownload(client.Context(), parent.ID) })
	processes := processtest.New(client).Respond("*", successfulMedia(nil)).PreventStrayProcesses()
	client.Attempt(jobs.ProcessMediaItem{ItemID: item.ID, RunID: item.RunID}).AssertSucceeded()
	client.AssertDatabaseHas("media_items", db.Values{"id": item.ID, "status": models.Ready, "bytes": 6})
	processes.AssertRanWhere(func(cmd *process.Command) bool {
		return filepath.Base(cmd.Program) == "ffmpeg" && strings.Contains(cmd.String(), "-ss 1.000") && strings.Contains(cmd.String(), "-t 5.000")
	})
	if _, err := os.Stat(filepath.Join(dir, "source.mp4")); !os.IsNotExist(err) {
		t.Fatal("temporary source was retained")
	}
}

func TestOneItemCanFailWithoutDiscardingOtherResults(t *testing.T) {
	client := tests.New(t)
	parent := client.Create(factories.Download)
	first := client.Create(factories.MediaItemFor(parent))
	if err := model.Update(client.Context(), &first, db.Values{"status": models.Ready, "bytes": 8}); err != nil {
		t.Fatal(err)
	}
	second := models.MediaItem{ID: "26443fe4-7b8b-4607-9e25-98d3d3937dba", RunID: "second", DownloadID: parent.ID, SourceID: "1002", Position: 2, Selected: true, Format: "mp4", Status: models.Queued}
	if err := model.Create(client.Context(), &second); err != nil {
		t.Fatal(err)
	}
	processtest.New(client).Respond("*", processtest.Result{ExitCode: 1, ErrorOutput: "Unavailable"})
	client.Attempt(jobs.ProcessMediaItem{ItemID: second.ID, RunID: second.RunID}).AssertFailed()
	client.AssertDatabaseHas("media_items", db.Values{"id": first.ID, "status": models.Ready, "bytes": 8})
	client.AssertDatabaseHas("media_items", db.Values{"id": second.ID, "status": models.Failed})
	client.AssertDatabaseHas("downloads", db.Values{"id": parent.ID, "status": models.Partial})
	if _, err := services.From(client.Context()).Files.Open(client.Context(), actions.ItemKey(second), "result.mp4"); !os.IsNotExist(err) {
		t.Fatalf("partial files remain: %v", err)
	}
}

func TestCancellationDuringConversionCannotPublishArtifacts(t *testing.T) {
	client := tests.New(t)
	parent := client.Create(factories.Download)
	item := client.Create(factories.MediaItemFor(parent))
	if err := model.Update(client.Context(), &item, db.Values{"format": "gif", "start_ms": 1000, "end_ms": 6000}); err != nil {
		t.Fatal(err)
	}
	dir := artifactDirectory(t, client, item)
	t.Cleanup(func() { _ = services.From(client.Context()).Files.RemoveDownload(client.Context(), parent.ID) })
	processtest.New(client).Respond("*", successfulMedia(func() error { return actions.CancelMediaItem(client.Context(), item) })).PreventStrayProcesses()
	client.Attempt(jobs.ProcessMediaItem{ItemID: item.ID, RunID: item.RunID}).AssertSucceeded()
	client.AssertDatabaseHas("media_items", db.Values{"id": item.ID, "status": models.Cancelled, "bytes": 0})
	if _, err := os.Stat(dir); !os.IsNotExist(err) {
		t.Fatalf("cancelled artifacts remain: %v", err)
	}
}

func TestAnOldAttemptCannotFailANewerRetry(t *testing.T) {
	client := tests.New(t)
	parent := client.Create(factories.Download)
	item := client.Create(factories.MediaItemFor(parent))
	oldRun := item.RunID
	if err := model.Update(client.Context(), &item, db.Values{"run_id": "new-run"}); err != nil {
		t.Fatal(err)
	}
	processes := processtest.New(client)
	client.Attempt(jobs.ProcessMediaItem{ItemID: item.ID, RunID: oldRun}).AssertSucceeded()
	if err := actions.FailMediaItem(client.Context(), item.ID, oldRun, errors.New("old attempt")); err != nil {
		t.Fatal(err)
	}
	processes.AssertNothingRan()
	client.AssertDatabaseHas("media_items", db.Values{"id": item.ID, "run_id": "new-run", "status": models.Queued})
}

func TestJobsWaitWhenAllGlobalSlotsAreOccupied(t *testing.T) {
	client := tests.New(t)
	parent := client.Create(factories.Download)
	item := client.Create(factories.MediaItemFor(parent))
	for slot := range 2 {
		lock := cache.Lock(fmt.Sprintf("downloads:slot:%d", slot), 5*time.Minute)
		acquired, err := lock.Acquire(client.Context())
		if err != nil || !acquired {
			t.Fatalf("acquire slot: %v", err)
		}
		defer lock.Release(client.Context())
	}
	processes := processtest.New(client)
	client.Attempt(jobs.ProcessMediaItem{ItemID: item.ID, RunID: item.RunID}).AssertReleasedAfter(2 * time.Second)
	processes.AssertNothingRan()
	client.AssertDatabaseHas("media_items", db.Values{"id": item.ID, "status": models.Queued})
}

func successfulMedia(duringConversion func() error) processtest.AnswerFunc {
	return func(cmd *process.Command) processtest.Answer {
		switch filepath.Base(cmd.Program) {
		case "yt-dlp":
			for _, arg := range cmd.Args {
				if arg == "--dump-single-json" {
					return processtest.Result{Output: twoMediaMetadata}
				}
			}
			output := ""
			for index, arg := range cmd.Args {
				if arg == "-o" && index+1 < len(cmd.Args) {
					output = filepath.Join(filepath.Dir(cmd.Args[index+1]), "source.mp4")
				}
			}
			if output == "" {
				return processtest.Result{ExitCode: 1, ErrorOutput: "Missing output path"}
			}
			if err := os.WriteFile(output, []byte("test mp4"), 0600); err != nil {
				return processtest.Result{ExitCode: 1, ErrorOutput: err.Error()}
			}
			return processtest.Result{Output: "download:100%\n"}
		case "ffprobe":
			duration := "60"
			if filepath.Base(cmd.Args[len(cmd.Args)-1]) == "result.gif" {
				duration = "5"
			}
			codec, container := "h264", "mov,mp4,m4a,3gp,3g2,mj2"
			if filepath.Base(cmd.Args[len(cmd.Args)-1]) == "result.gif" {
				codec, container = "gif", "gif"
			}
			return processtest.Result{Output: fmt.Sprintf(`{"format":{"duration":%q,"format_name":%q,"tags":{"major_brand":"isom"}},"streams":[{"codec_type":"video","codec_name":%q,"width":480,"height":270}]}`, duration, container, codec)}
		case "ffmpeg":
			if err := os.WriteFile(cmd.Args[len(cmd.Args)-1], []byte("GIF89a"), 0600); err != nil {
				return processtest.Result{ExitCode: 1, ErrorOutput: err.Error()}
			}
			if duringConversion != nil {
				if err := duringConversion(); err != nil {
					return processtest.Result{ExitCode: 1, ErrorOutput: err.Error()}
				}
			}
			return processtest.Result{Output: "out_time_us=5000000\n"}
		default:
			return processtest.Result{ExitCode: 1, ErrorOutput: "Unexpected tool: " + cmd.Program}
		}
	}
}

func TestInspectionCanProceedWhileMediaSlotsAreOccupied(t *testing.T) {
	client := tests.New(t)
	parent := client.Create(factories.Download)
	for slot := range 2 {
		lock := cache.Lock(fmt.Sprintf("downloads:slot:%d", slot), 5*time.Minute)
		ok, err := lock.Acquire(client.Context())
		if err != nil || !ok {
			t.Fatal("cannot acquire media slot", err)
		}
		defer lock.Release(client.Context())
	}
	processes := processtest.New(client).Respond("*", processtest.Result{Output: twoMediaMetadata}).PreventStrayProcesses()
	client.Attempt(jobs.ProcessDownload{DownloadID: parent.ID}).AssertSucceeded()
	client.AssertDatabaseHas("downloads", db.Values{"id": parent.ID, "status": models.Selecting})
	if len(processes.Ran()) != 1 {
		t.Fatal("inspection repeated extraction")
	}
}

func TestInspectionMetadataIsReusedAcrossSelectedItems(t *testing.T) {
	client := tests.New(t)
	parent := client.Create(factories.Download)
	t.Cleanup(func() { _ = services.From(client.Context()).Files.RemoveDownload(client.Context(), parent.ID) })
	processes := processtest.New(client).Respond("*", successfulMedia(nil)).PreventStrayProcesses()
	client.Attempt(jobs.ProcessDownload{DownloadID: parent.ID}).AssertSucceeded()
	items, err := model.Query[models.MediaItem]().WhereEq("download_id", parent.ID).Get(client.Context())
	if err != nil {
		t.Fatal(err)
	}
	for _, item := range items {
		if item.Metadata == "" {
			t.Fatal("inspection metadata was not retained")
		}
		if err := model.Update(client.Context(), &item, db.Values{"selected": true, "run_id": "test-run", "status": models.Queued}); err != nil {
			t.Fatal(err)
		}
		client.Attempt(jobs.ProcessMediaItem{ItemID: item.ID, RunID: item.RunID}).AssertSucceeded()
	}
	extracts, downloads := 0, 0
	for _, cmd := range processes.Ran() {
		for _, arg := range cmd.Args {
			if arg == "--dump-single-json" {
				extracts++
			}
			if arg == "--load-info-json" {
				downloads++
			}
		}
	}
	if extracts != 1 || downloads != 2 {
		t.Fatalf("extractions=%d, cached downloads=%d", extracts, downloads)
	}
}
