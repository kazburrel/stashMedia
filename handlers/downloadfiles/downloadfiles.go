package downloadfiles

import (
	"errors"
	"io/fs"
	"net/http"

	"go.laravel.com/web"

	"app/artifacts"
	"app/models"
	"app/responses"
	"app/services"
)

type Options struct {
	Save bool `json:"save"`
}

func Show(r *web.Request) *web.Response {
	download, err := models.FindDownload(r, r.PathValue("download"), r.Session().ID())
	if err != nil {
		return web.Fail(err)
	}
	if download.Status != models.Ready {
		return web.Abort(http.StatusNotFound)
	}
	format, filename := r.PathValue("format"), "result.gif"
	if format == "mp4" {
		filename = "source.mp4"
	} else if format != "gif" {
		return web.Abort(http.StatusNotFound)
	}
	options, err := r.Query[Options]()
	if err != nil {
		return web.Fail(err)
	}
	file, err := services.From(r).Files.Open(r, artifacts.Key{DownloadID: download.ID}, filename)
	if errors.Is(err, fs.ErrNotExist) {
		return web.Abort(http.StatusNotFound)
	}
	if err != nil {
		return web.Fail(err)
	}
	return responses.File(r, file, options.Save, "stashmedia-"+download.ID+"."+format)
}
