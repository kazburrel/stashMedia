package responses_test

import (
	"bytes"
	"net/http"
	"testing"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/db"
	"go.laravel.com/db/postgres"
	"go.laravel.com/laraveltest"
	"go.laravel.com/routing"
	"go.laravel.com/web"

	"app/artifacts"
	"app/responses"
)

type content struct{ *bytes.Reader }

func (c content) Close() error { return nil }

func TestCompletedFilesRevalidateWithoutTransferringTheBodyAgain(t *testing.T) {
	client := laraveltest.New(t, laravel.Options{Drivers: []db.Driver{postgres.Driver}, Routes: laravel.Routes{Web: func(r *routing.Router, _ *config.Config) {
		r.Get("/fixture", func(r *web.Request) *web.Response {
			return responses.File(r, artifacts.File{Name: "result.mp4", Size: 8, Modified: time.Unix(1700000000, 123), Content: content{bytes.NewReader([]byte("test mp4"))}}, false, "fixture.mp4")
		})
	}}}, laraveltest.Env(map[string]string{"SESSION_DRIVER": "memory", "CACHE_STORE": "memory", "OTEL_SDK_DISABLED": "true"}))
	response := client.Get("/fixture").AssertOK().AssertHeader("Cache-Control", "private, no-cache, must-revalidate")
	client.WithHeader("If-None-Match", response.Header.Get("ETag")).Get("/fixture").AssertStatus(http.StatusNotModified).AssertDontSee("test mp4")
	client.WithHeader("Range", "bytes=0-3").Get("/fixture").AssertStatus(http.StatusPartialContent).AssertSee("test")
}
