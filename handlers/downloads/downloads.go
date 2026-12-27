package downloads

import (
	"encoding/json"
	"errors"
	"net/http"

	"go.laravel.com/date"
	"go.laravel.com/head"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/actions"
	"app/media"
	"app/models"
	"app/services"
)

type NewDownload struct {
	RecaptchaToken string `json:"recaptcha_token"`
	URL            string `json:"url"`
	Authorized     bool   `json:"authorized"`
}

func (f *NewDownload) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.URL, rule.Required, rule.Max(2048)), rule.Field(&f.Authorized, rule.Accepted), rule.Field(&f.RecaptchaToken, rule.Max(8192)))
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
	if err := services.From(r).Recaptcha.Verify(r, form.RecaptchaToken, "inspect", date.Now(r)); err != nil {
		return web.Invalid("recaptcha_token", err.Error())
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
	head.Merge(r, head.Head{Title: "Your media download"})
	download, err := models.FindDownload(r, r.PathValue("download"), r.Session().ID())
	if err != nil {
		return web.Fail(err)
	}
	items, err := model.Query[models.MediaItem]().Select("id", "position", "title", "thumbnail", "kind", "duration_ms", "selected", "format", "start_ms", "end_ms", "status", "progress", "failure", "bytes", "quality", "gif_preset", "quality_options", "width", "height").WhereEq("download_id", download.ID).OrderBy("position").Get[models.MediaItem](r)
	if err != nil {
		return web.Fail(err)
	}
	if items == nil {
		items = []models.MediaItem{}
	}
	type itemView struct {
		models.MediaItem
		Qualities []media.QualityOption `json:"qualities"`
	}
	views := make([]itemView, 0, len(items))
	for _, item := range items {
		qualities := []media.QualityOption{}
		_ = json.Unmarshal([]byte(item.QualityOptions), &qualities)
		if len(qualities) == 0 && (item.Status == models.Available || item.Status == models.Failed || item.Status == models.Cancelled) {
			legacy, err := model.Query[models.MediaItem]().Select("id", "metadata").WhereEq("id", item.ID).First[models.MediaItem](r)
			if err != nil {
				return web.Fail(err)
			}
			if legacy.Metadata != "" {
				qualities = media.QualityOptions(legacy.Metadata)
			}
		}
		if len(qualities) == 0 {
			qualities = []media.QualityOption{{Value: "original", Label: "Original quality", Supported: true}}
		}
		views = append(views, itemView{item, qualities})
	}
	return inertia.Render("Downloads/Create", inertia.Props{"download": download, "items": views, "missingTools": []string{}, "downloadsEnabled": services.DownloadsAllowed(r)})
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
