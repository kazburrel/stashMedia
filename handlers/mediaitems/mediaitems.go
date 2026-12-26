package mediaitems

import (
	"go.laravel.com/web"

	"app/actions"
	"app/models"
)

func Destroy(r *web.Request) *web.Response {
	item, parent, err := models.FindMediaItem(r, r.PathValue("item"), r.Session().ID())
	if err != nil {
		return web.Fail(err)
	}
	if err := actions.CancelMediaItem(r, item); err != nil {
		return web.Fail(err)
	}
	return web.Redirect("/downloads/" + parent.ID)
}
