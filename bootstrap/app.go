package bootstrap

import (
	laravel "go.laravel.com"
	"go.laravel.com/auth"
	"go.laravel.com/config"
	"go.laravel.com/db"
	"go.laravel.com/db/postgres"
	"go.laravel.com/head"
	"go.laravel.com/inertia"
	"go.laravel.com/web"

	"app/commands"
	"app/database/migrations"
	"app/database/schema"
	"app/database/seeders"
	"app/jobs"
	"app/listeners"
	"app/models"
	"app/resources"
	"app/routes"
	"app/seo"
	"app/services"
)

func Options() laravel.Options {
	return laravel.Options{
		Errors: web.Errors{DontFlash: []string{"recaptcha_token"}},
		Routes: laravel.Routes{
			Web:      routes.Web,
			API:      routes.API,
			Channels: routes.Channels,
			Health:   "/up",
		},
		Middleware: func(m *laravel.Middleware, cfg *config.Config) {
			m.Web.Append(auth.Session[models.User]{})

			m.Web.Append(inertia.Middleware{
				Share:     share,
				ErrorPage: "Error",
			})
			m.Web.Append(seo.Middleware{BaseURL: cfg.App.URL})
		},
		Views: resources.Views,
		Head:  head.Config{Defaults: head.Head{TitleTemplate: "%s · StashMedia", SiteName: "StashMedia", Type: "website", TwitterCard: "summary"}, Errors: func(int) head.Head { return head.Head{Robots: "noindex, nofollow"} }},

		Drivers:    []db.Driver{postgres.Driver},
		Migrations: migrations.All,
		Schema:     schema.Dumps,
		Seeders:    seeders.All,

		Commands:  commands.All,
		Schedule:  commands.Schedule,
		Listeners: listeners.All,
		Jobs:      jobs.All,

		Services: laravel.BuildServices(func(env *config.Env, app *laravel.App) services.Services {
			return services.New(env, app, jobs.Dispatcher{})
		}),
	}
}

func share(r *web.Request) (inertia.Props, error) {
	page, _ := seo.Find(r.URL.Path)
	return inertia.Props{
		"publicPage": page,
		"recaptcha":  services.From(r).Recaptcha.Public(),
		"name":       config.From(r).App.Name,
		"status":     r.Session().Get("status"),
	}, nil
}
