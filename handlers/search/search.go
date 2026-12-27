package search

import (
	"go.laravel.com/web"

	"app/seo"
	"app/services"
)

func Show(r *web.Request) *web.Response {
	if r.URL.Path == "/robots.txt" {
		return web.Text(seo.Robots(services.From(r).PublicURL)).WithHeader("Content-Type", "text/plain; charset=utf-8")
	}
	data, err := seo.Sitemap(services.From(r).PublicURL)
	if err != nil {
		return web.Fail(err)
	}
	return web.Text(string(data)).WithHeader("Content-Type", "application/xml; charset=utf-8")
}
