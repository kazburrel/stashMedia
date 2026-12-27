package feature_test

import (
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/processtest"
	"go.laravel.com/queuetest"

	"app/jobs"
	"app/models"
	"app/tests"
)

const qualityMetadata = `{"entries":[{"id":"1001","duration":8,"formats":[{"format_id":"hd","url":"https://video.twimg.com/a.mp4","ext":"mp4","vcodec":"avc1","acodec":"none","width":1280,"height":720,"filesize":5000}]},{"id":"1002","duration":8,"formats":[{"format_id":"small","url":"https://video.twimg.com/b.mp4","ext":"mp4","vcodec":"avc1","acodec":"none","width":640,"height":360,"filesize":2000}]}]}`

func TestBulkQualitiesAreValidatedAgainstServerMetadata(t *testing.T) {
	client := tests.New(t)
	queued := queuetest.New(client)
	parent := submitPost(t, client)
	processtest.New(client).Respond("*", processtest.Result{Output: qualityMetadata}).PreventStrayProcesses()
	client.Attempt(jobs.ProcessDownload{DownloadID: parent.ID}).AssertSucceeded()
	items, err := model.Query[models.MediaItem]().WhereEq("download_id", parent.ID).OrderBy("position").Get(client.Context())
	if err != nil {
		t.Fatal(err)
	}
	path := "/downloads/" + parent.ID + "/selections"
	client.PostJSON(path, map[string]any{"items": []any{
		map[string]any{"id": items[0].ID, "format": "mp4", "quality": "720"},
		map[string]any{"id": items[1].ID, "format": "mp4", "quality": "1080", "width": 1920, "height": 1080},
	}}).AssertUnprocessable().AssertInvalid("items")
	client.AssertDatabaseHas("media_items", db.Values{"id": items[0].ID, "status": models.Available})
	queued.AssertNotPushed[jobs.ProcessMediaItem]()
	client.PostJSON(path, map[string]any{"items": []any{
		map[string]any{"id": items[0].ID, "format": "mp4", "quality": "360"},
		map[string]any{"id": items[1].ID, "format": "gif", "gif_preset": "small", "start_ms": 0, "end_ms": 4000},
	}}).AssertRedirect("/downloads/" + parent.ID)
	client.AssertDatabaseHas("media_items", db.Values{"id": items[0].ID, "quality": "360", "status": models.Queued})
	client.AssertDatabaseHas("media_items", db.Values{"id": items[1].ID, "gif_preset": "small", "status": models.Queued})
	pushed := queued.Pushed[jobs.ProcessMediaItem]()
	if len(pushed) != 2 {
		t.Fatalf("got %d independent jobs", len(pushed))
	}
}
