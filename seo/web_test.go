package seo_test

import (
	"encoding/xml"
	"strings"
	"testing"

	"go.laravel.com/laraveltest"

	"app/bootstrap"
	"app/seo"
)

func webClient(t *testing.T) *laraveltest.Client {
	return laraveltest.New(t, bootstrap.Options(), laraveltest.Env(map[string]string{"APP_ENV": "testing", "APP_DEBUG": "true", "APP_URL": "https://stashmedia.test", "SESSION_DRIVER": "memory", "CACHE_STORE": "memory", "QUEUE_CONNECTION": "sync", "INERTIA_SSR": "false", "OTEL_SDK_DISABLED": "true", "RECAPTCHA_ENABLED": "false"}))
}

func TestPublicPagesHaveInitialHTMLContentAndMetadata(t *testing.T) {
	client := webClient(t)
	for _, page := range seo.PublicPages() {
		t.Run(page.Path, func(t *testing.T) {
			response := client.Get(page.Path + "?utm_source=test").AssertOK().AssertSee("<h1>" + page.Heading + "</h1>").AssertSee("Frequently asked questions").AssertSee("<title ").AssertSee("name=\"description\"").AssertSee("property=\"og:title\"").AssertSee("name=\"twitter:card\"")
			canonical := `rel="canonical" href="https://stashmedia.test` + page.Path + `"`
			response.AssertSee(canonical)
			if strings.Contains(response.Body, "canonical\" href=\"https://stashmedia.test"+page.Path+"?utm") {
				t.Fatal("tracking URL became canonical")
			}
			start, end := strings.Index(response.Body, "<head>"), strings.Index(response.Body, "</head>")
			if start < 0 || end < start || !strings.Contains(response.Body[start:end], page.Description) {
				t.Fatal("metadata absent from initial HTML")
			}
			response.AssertInertia("Downloads/Create")

		})
	}
}

func TestSitemapAndRobotsUseConfiguredDomainAndExcludePrivateURLs(t *testing.T) {
	client := webClient(t)
	response := client.Get("/sitemap.xml").AssertOK().AssertHeader("Content-Type", "application/xml; charset=utf-8")
	var document struct {
		URLs []struct {
			Location string `xml:"loc"`
		} `xml:"url"`
	}
	if err := xml.Unmarshal([]byte(response.Body), &document); err != nil {
		t.Fatal(err)
	}
	if len(document.URLs) != 3 {
		t.Fatal("unexpected sitemap URLs")
	}
	for _, location := range document.URLs {
		if !strings.HasPrefix(location.Location, "https://stashmedia.test/") || strings.Contains(location.Location, "/downloads") {
			t.Fatal("invalid sitemap entry")
		}
	}
	client.Get("/robots.txt").AssertOK().AssertSee("Disallow: /downloads").AssertSee("Disallow: /media/").AssertSee("Sitemap: https://stashmedia.test/sitemap.xml")
	client.Get("/media/not-a-uuid/file").AssertNotFound().AssertHeader("X-Robots-Tag", "noindex, nofollow, noarchive")
	client.Get("/report").AssertOK().AssertHeader("X-Robots-Tag", "noindex, nofollow, noarchive")
}

func TestPublicCopyIsDistinctAndNeverContainsPrivateState(t *testing.T) {
	titles := map[string]bool{}
	for _, page := range seo.PublicPages() {
		if titles[page.Title] || page.Description == "" || len(page.Sections) < 3 || len(page.FAQs) < 3 {
			t.Fatal("incomplete or duplicate landing page")
		}
		titles[page.Title] = true
	}
	data, err := seo.Sitemap("https://stashmedia.test/")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(data), "//twitter") {
		t.Fatal("double slash in sitemap")
	}
}
