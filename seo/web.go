package seo

import (
	"encoding/xml"

	"go.laravel.com/head"
	"go.laravel.com/inertia"
	"go.laravel.com/web"
)

type Middleware struct{ BaseURL string }

func (m Middleware) Handle(r *web.Request, next web.Next) *web.Response {
	if r.URL.Path == "/sitemap.xml" || r.URL.Path == "/robots.txt" {
		return next(r)
	}
	page, public := Find(r.URL.Path)
	if public && r.Method == "GET" {
		head.Merge(r, head.Head{Title: page.Title, Description: page.Description, Canonical: head.CanonicalURL(BaseURL(m.BaseURL) + page.Path), Robots: "index, follow", Type: "website", SiteName: "StashMedia", TwitterCard: "summary_large_image", Images: []head.Image{{URL: BaseURL(m.BaseURL) + "/social.png", Alt: "StashMedia download arrow", Width: 1200, Height: 630}}})
		inertia.ViewData(r, "publicPage", page)
	} else {
		head.Merge(r, head.Head{Robots: "noindex, nofollow, noarchive"})
	}
	response := next(r)
	if !public {
		response = response.WithHeader("X-Robots-Tag", "noindex, nofollow, noarchive")
	}
	return response
}

func Sitemap(base string) ([]byte, error) {
	type location struct {
		URL string `xml:"loc"`
	}
	data := struct {
		XMLName   xml.Name   `xml:"urlset"`
		Namespace string     `xml:"xmlns,attr"`
		URLs      []location `xml:"url"`
	}{Namespace: "http://www.sitemaps.org/schemas/sitemap/0.9"}
	for _, page := range pages {
		data.URLs = append(data.URLs, location{BaseURL(base) + page.Path})
	}
	body, err := xml.Marshal(data)
	return append([]byte(xml.Header), body...), err
}
func Robots(base string) string {
	return "User-agent: *\nAllow: /\nDisallow: /downloads\nDisallow: /media/\nDisallow: /report\nDisallow: /api/\nSitemap: " + BaseURL(base) + "/sitemap.xml\n"
}
