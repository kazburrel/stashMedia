package downloadarchives

import (
	"errors"
	"io"
	"net/http"

	"go.laravel.com/web"

	"app/downloads"
	"app/models"
	"app/services"
)

type Options struct {
	Items []string `json:"items"`
}

func Show(r *web.Request) *web.Response {
	parent, err := models.FindDownload(r, r.PathValue("download"), r.Session().ID())
	if err != nil {
		return web.Fail(err)
	}
	options, err := r.Query[Options]()
	if err != nil {
		return web.Fail(err)
	}
	archive, err := services.From(r).Archives.Prepare(r, parent, options.Items)
	switch {
	case errors.Is(err, downloads.ErrInvalidSelection):
		return web.Abort(http.StatusUnprocessableEntity)
	case errors.Is(err, downloads.ErrPending):
		return web.Abort(http.StatusConflict)
	case errors.Is(err, downloads.ErrUnavailable):
		return web.Abort(http.StatusNotFound)
	case err != nil:
		return web.Fail(err)
	}
	return web.StreamDownload(archive.Name, func(output io.Writer) error { return archive.Write(r, output) }).WithHeader("Cache-Control", "private, no-store").WithHeader("X-Content-Type-Options", "nosniff")
}
