package downloads

import (
	"errors"
	"net/http"

	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/actions"

	"app/models"
	"app/services"
)

type NewDownload struct {
	URL        string `json:"url"`
	Authorized bool   `json:"authorized"`
}

func (f *NewDownload) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.URL, rule.Required, rule.Max(2048)), rule.Field(&f.Authorized, rule.Accepted))
}

func Create(r *web.Request) *web.Response {
	missing := services.From(r).MissingTools()
	return inertia.Render("Downloads/Create", inertia.Props{"download": nil, "items": []models.MediaItem{}, "missingTools": missing, "downloadsEnabled": services.DownloadsAllowed(r)})
}

func Store(r *web.Request) *web.Response {
	if !services.DownloadsAllowed(r) {
		return web.Abort(http.StatusServiceUnavailable)
	}
	form, err := r.Validate[NewDownload]()
	if err != nil {
		return web.Fail(err)
	}

	download, err := services.From(r).Downloads.Submit(r, r.Session().ID(), form.URL, form.Authorized)
	if err != nil {
		var invalid *actions.InputError
		if errors.Is(err, actions.ErrBusy) || errors.Is(err, actions.ErrTooMany) || errors.As(err, &invalid) {
			return web.Invalid("url", err.Error())
		}
		return web.Fail(err)
	}
	return web.Redirect("/downloads/" + download.ID)
}

func Show(r *web.Request) *web.Response {
	download, err := models.FindDownload(r, r.PathValue("download"), r.Session().ID())
	if err != nil {
		return web.Fail(err)
	}
	items, err := model.Query[models.MediaItem]().Select("id", "position", "title", "thumbnail", "kind", "duration_ms", "selected", "format", "start_ms", "end_ms", "status", "progress", "failure", "bytes").WhereEq("download_id", download.ID).OrderBy("position").Get[models.MediaItem](r)
	if err != nil {
		return web.Fail(err)
	}
	if items == nil {
		items = []models.MediaItem{}
	}
	return inertia.Render("Downloads/Create", inertia.Props{"download": download, "items": items, "missingTools": []string{}, "downloadsEnabled": services.DownloadsAllowed(r)})
}

func Destroy(r *web.Request) *web.Response {
	download, err := models.FindDownload(r, r.PathValue("download"), r.Session().ID())
	if err != nil {
		return web.Fail(err)
	}
	if err := actions.CancelDownload(r, download); err != nil {
		return web.Fail(err)
	}
	return web.Redirect("/downloads/" + download.ID)
}
