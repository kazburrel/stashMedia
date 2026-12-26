package legal

import (
	"net/http"

	"go.laravel.com/inertia"
	"go.laravel.com/web"
)

func Show(r *web.Request) *web.Response {
	page := r.PathValue("page")
	if page != "privacy" && page != "copyright" && page != "terms" {
		return web.Abort(http.StatusNotFound)
	}
	return inertia.Render("Legal/Show", inertia.Props{"section": page})
}
