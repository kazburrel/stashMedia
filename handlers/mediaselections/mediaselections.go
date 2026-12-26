package mediaselections

import (
	"errors"
	"net/http"

	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/actions"
	"app/media"
	"app/models"
	"app/services"
)

type NewSelection struct {
	Items []actions.Selection `json:"items"`
}

func (f *NewSelection) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.Items, rule.Required, rule.Max(media.MaxItems)))
}
func Store(r *web.Request) *web.Response {
	if !services.DownloadsAllowed(r) {
		return web.Abort(http.StatusServiceUnavailable)
	}
	parent, err := models.FindDownload(r, r.PathValue("download"), r.Session().ID())
	if err != nil {
		return web.Fail(err)
	}
	form, err := r.Validate[NewSelection]()
	if err != nil {
		return web.Fail(err)
	}
	err = services.From(r).Downloads.Select(r, parent, form.Items)
	if err != nil {
		var invalid *actions.InputError
		if errors.As(err, &invalid) || errors.Is(err, actions.ErrBusy) || errors.Is(err, actions.ErrStorageFull) {
			return web.Invalid("items", err.Error())
		}
		return web.Fail(err)
	}
	return web.Redirect("/downloads/" + parent.ID)
}
