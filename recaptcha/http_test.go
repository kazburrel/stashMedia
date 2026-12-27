package recaptcha_test

import (
	"io"
	"net/http"
	"strings"
	"testing"

	"go.laravel.com/laraveltest"
	"go.laravel.com/queuetest"

	"app/bootstrap"
	"app/services"
)

func TestPublicNavigationDoesNotVerifyAndFailedInspectionDoesNotQueue(t *testing.T) {
	client := laraveltest.New(t, bootstrap.Options(), laraveltest.Env(map[string]string{"APP_ENV": "testing", "SESSION_DRIVER": "memory", "CACHE_STORE": "memory", "QUEUE_CONNECTION": "sync", "INERTIA_SSR": "false", "RECAPTCHA_ENABLED": "true", "RECAPTCHA_SITE_KEY": "public-only", "RECAPTCHA_SECRET_KEY": "never-expose-this-secret", "APP_URL": "https://stashmedia.test", "OTEL_SDK_DISABLED": "true"}))
	queued := queuetest.New(client)
	calls := 0
	services.From(client.Context()).Recaptcha.Client = &http.Client{Transport: transport(func(*http.Request) (*http.Response, error) {
		calls++
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{"success":false}`))}, nil
	})}
	client.Get("/").AssertOK().AssertDontSee("never-expose-this-secret").AssertDontSee("google.com/recaptcha/api.js")
	if calls != 0 {
		t.Fatal("navigation contacted verification provider")
	}
	client.PostJSON("/downloads", map[string]any{"url": "https://x.com/i/status/123", "authorized": true}).AssertUnprocessable().AssertInvalid("recaptcha_token")
	if calls != 0 {
		t.Fatal("missing token contacted provider")
	}
	client.PostJSON("/downloads", map[string]any{"url": "https://x.com/i/status/123", "authorized": true, "recaptcha_token": "rejected"}).AssertUnprocessable().AssertInvalid("recaptcha_token")
	if calls != 1 {
		t.Fatal("verification was not called")
	}
	queued.AssertNothingPushed()
}
