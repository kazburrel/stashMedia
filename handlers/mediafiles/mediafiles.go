package mediafiles

import (
	"errors"
	"io/fs"
	"net/http"

	"go.laravel.com/web"

	"app/actions"
	"app/models"
	"app/responses"
	"app/services"
)

type Options struct {
	Save bool `json:"save"`
}

func Show(r *web.Request) *web.Response {
	item, _, err := models.FindMediaItem(r, r.PathValue("item"), r.Session().ID())
	if err != nil {
		return web.Fail(err)
	}
	if item.Status != models.Ready || (item.Format != "mp4" && item.Format != "gif") {
		return web.Abort(http.StatusNotFound)
	}
	options, err := r.Query[Options]()
	if err != nil {
		return web.Fail(err)
	}
	file, err := services.From(r).Files.Open(r, actions.ItemKey(item), "result."+item.Format)
	if errors.Is(err, fs.ErrNotExist) {
		return web.Abort(http.StatusNotFound)
	}
	if err != nil {
		return web.Fail(err)
	}
	return responses.File(r, file, options.Save, "stashmedia-"+item.ID+"."+item.Format)
}
