package routes

import (
	"net/http"

	"go.laravel.com/config"
	"go.laravel.com/middleware"
	"go.laravel.com/routing"
	"go.laravel.com/web"

	"app/handlers/downloadarchives"
	"app/handlers/downloadfiles"
	"app/handlers/downloads"
	"app/handlers/legal"
	"app/handlers/mediafiles"
	"app/handlers/mediaitems"
	"app/handlers/mediaselections"
	"app/handlers/reports"
	"app/handlers/search"
)

func Web(route *routing.Router, cfg *config.Config) {
	route.Get("/", downloads.Create).Name("downloads.create")
	route.Get("/twitter-video-downloader", downloads.Create)
	route.Get("/twitter-gif-downloader", downloads.Create)
	route.Get("/sitemap.xml", search.Show)
	route.Get("/robots.txt", search.Show)
	route.Post("/downloads", downloads.Store).Name("downloads.store").Middleware(middleware.ThrottlePerMinute(5).WithBucket("downloads"))
	route.Get("/downloads/{download}", downloads.Show).Name("downloads.show")
	route.Delete("/downloads/{download}", downloads.Destroy).Name("downloads.destroy")
	route.Get("/downloads/{download}/files/{format}", downloadfiles.Show).Name("downloadfiles.show")

	route.Post("/downloads/{download}/selections", mediaselections.Store).Name("mediaselections.store").Middleware(middleware.ThrottlePerMinute(10).WithBucket("selections"))
	route.Delete("/media/{item}", mediaitems.Destroy).Name("mediaitems.destroy")
	route.Get("/media/{item}/file", mediafiles.Show).Name("mediafiles.show")
	route.Get("/downloads/{download}/archive", downloadarchives.Show).Name("downloadarchives.show").Middleware(middleware.ThrottlePerMinute(3).WithBucket("archives"))
	route.Get("/report", reports.Create).Name("reports.create")
	route.Post("/report", reports.Store).Name("reports.store").Middleware(middleware.ThrottlePerHour(3).WithBucket("reports"))
	route.Get("/legal/{page}", legal.Show).Name("legal.show")

	route.Fallback(func(*web.Request) *web.Response {
		return web.Abort(http.StatusNotFound)
	})
}
