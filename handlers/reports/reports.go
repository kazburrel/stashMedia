package reports

import (
	"go.laravel.com/date"
	"go.laravel.com/head"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/media"
	"app/models"
	"app/services"
)

type NewReport struct {
	RecaptchaToken string `json:"recaptcha_token"`
	URL            string `json:"url"`
	RequestID      string `json:"request_id"`
	Email          string `json:"email"`
	Reason         string `json:"reason"`
}

func (f *NewReport) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.RecaptchaToken, rule.Max(8192)),
		rule.Field(&f.URL, rule.Required, rule.Max(2048)),
		rule.Field(&f.RequestID, rule.Max(36)),
		rule.Field(&f.Email, rule.Required, rule.Email, rule.Max(254)),
		rule.Field(&f.Reason, rule.Required, rule.Min(20), rule.Max(3000)),
	)
}
func Create(r *web.Request) *web.Response {
	head.Merge(r, head.Head{Title: "Report misuse", Description: "Report a copyright, privacy or other misuse concern to the StashMedia operator."})
	sent, _ := r.Session().Get("report_sent").(bool)
	return inertia.Render("Reports/Create", inertia.Props{"sent": sent})
}
func Store(r *web.Request) *web.Response {
	form, err := r.Validate[NewReport]()
	if err != nil {
		return web.Fail(err)
	}
	url, err := media.PostURL(form.URL)
	if err != nil {
		return web.Invalid("url", err.Error())
	}
	if err := services.From(r).Recaptcha.Verify(r, form.RecaptchaToken, "report", date.Now(r)); err != nil {
		return web.Invalid("recaptcha_token", err.Error())
	}
	report := models.MisuseReport{URL: url, RequestID: form.RequestID, Email: form.Email, Reason: form.Reason}
	if err := model.Create(r, &report); err != nil {
		return web.Fail(err)
	}
	r.Session().Flash("report_sent", true)
	return web.Redirect("/report")
}
