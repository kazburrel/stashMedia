package feature_test

import (
	"testing"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/laraveltest"

	"app/actions"
	"app/services"
	"app/tests"
)

func TestReportsArePrivateAndExpireAfterThirtyDays(t *testing.T) {
	client := tests.New(t)
	client.PostJSON("/report", map[string]string{"url": "https://x.com/example/status/123", "email": "reporter@example.test", "reason": "This post allegedly contains media used without permission."}).AssertRedirect("/report")
	client.AssertDatabaseHas("misuse_reports", db.Values{"url": "https://x.com/i/status/123", "email": "reporter@example.test"})
	client.Get("/reports").AssertNotFound()
	client.Travel(31 * time.Hour * 24)
	if err := actions.PruneDownloads(client.Context(), services.From(client.Context()).Files); err != nil {
		t.Fatal(err)
	}
	client.AssertDatabaseCount("misuse_reports", 0)
}

func TestReportsValidateInputsAndLegalPagesAreAvailable(t *testing.T) {
	client := tests.New(t)
	client.PostJSON("/report", map[string]string{"url": "https://evil.test/", "email": "invalid", "reason": "short"}).AssertUnprocessable().AssertInvalid("email", "reason")
	for _, path := range []string{"/legal/privacy", "/legal/copyright", "/legal/terms", "/report"} {
		client.Get(path).AssertOK()
	}
	client.Get("/legal/unknown").AssertNotFound()
}

func TestPublicDownloadsRemainDisabledBeforeReleaseReview(t *testing.T) {
	client := tests.New(t, laraveltest.Env(map[string]string{"APP_ENV": "production", "PUBLIC_DOWNLOADS_ENABLED": "false"}))
	client.Get("/").AssertOK().AssertInertia("Downloads/Create").AssertProp("downloadsEnabled", false)
	client.PostJSON("/downloads", map[string]any{"url": "https://x.com/example/status/123", "authorized": true}).AssertStatus(503)
	client.AssertDatabaseCount("downloads", 0)
}
