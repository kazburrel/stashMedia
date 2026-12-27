package feature_test

import (
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/processtest"
	"go.laravel.com/queuetest"

	"app/jobs"
	"app/models"
	"app/services"
	"app/tests"
)

func TestEnabledRecaptchaRejectsInspectionBeforeQueuing(t *testing.T) {
	client := tests.New(t, laraveltest.Env(map[string]string{"RECAPTCHA_ENABLED": "true", "RECAPTCHA_SITE_KEY": "", "RECAPTCHA_SECRET_KEY": ""}))
	queued := queuetest.New(client)
	client.PostJSON("/downloads", map[string]any{"url": "https://x.com/i/status/123", "authorized": true}).AssertUnprocessable().AssertInvalid("recaptcha_token")
	queued.AssertNothingPushed()
	client.AssertDatabaseCount("downloads", 0)
}

func TestEnabledRecaptchaProtectsProcessingButNotNavigation(t *testing.T) {
	client := tests.New(t)
	queued := queuetest.New(client)
	parent := submitPost(t, client)
	processtest.New(client).Respond("*", processtest.Result{Output: twoMediaMetadata})
	client.Attempt(jobs.ProcessDownload{DownloadID: parent.ID}).AssertSucceeded()
	items, err := model.Query[models.MediaItem]().WhereEq("download_id", parent.ID).Get(client.Context())
	if err != nil {
		t.Fatal(err)
	}
	// Enabling verification only after inspection mirrors an operator enabling it for an existing job.
	services.From(client.Context()).Recaptcha.Enabled = true
	client.Get("/downloads/" + parent.ID).AssertOK()
	client.PostJSON("/downloads/"+parent.ID+"/selections", map[string]any{"items": []any{map[string]any{"id": items[0].ID, "format": "mp4"}}}).AssertUnprocessable().AssertInvalid("recaptcha_token")
	client.AssertDatabaseHas("media_items", db.Values{"id": items[0].ID, "status": models.Available})
	queued.AssertNotPushed[jobs.ProcessMediaItem]()
}
