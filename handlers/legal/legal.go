package legal

import (
	"net/http"

	"go.laravel.com/head"
	"go.laravel.com/inertia"
	"go.laravel.com/web"
)

func Show(r *web.Request) *web.Response {
	page := r.PathValue("page")
	if page != "privacy" && page != "copyright" && page != "terms" {
		return web.Abort(http.StatusNotFound)
	}
	head.Merge(r, head.Head{Title: map[string]string{"privacy": "Privacy", "copyright": "Copyright and authorised use", "terms": "Terms of use"}[page]})
	return inertia.Render("Legal/Show", inertia.Props{"section": page})
}
