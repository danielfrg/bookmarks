package bootstrap

import (
	"net/url"
	"slices"
	"strings"

	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/middleware"
	"go.laravel.com/routing"
	"go.laravel.com/web"

	"app/commands"
	"app/database/migrations"
	"app/database/schema"
	"app/http/guard"
	"app/jobs"
	"app/resources"
	"app/routes"
	"app/services"
	"app/support/sqlite"
)

func Options() laravel.Options {
	// Routes and middleware are built before any service exists, so they take the app's settings from here...
	var settings services.Bookmarks

	return laravel.Options{
		Configure: func(cfg *config.Config, env *config.Env) {
			// The framework's own name is its default; this app has one.
			if cfg.App.Name == "Laravel" {
				cfg.App.Name = "Bookmarks"
			}

			settings = services.BookmarksFromEnv(env, cfg.App.BasePath)
		},
		Routes: laravel.Routes{
			Web: func(route *routing.Router, cfg *config.Config) {
				routes.Web(route, uploads(settings))
			},
			API: func(route *routing.Router, cfg *config.Config) {
				routes.API(route, uploads(settings))
			},
			Bare:   routes.Bare,
			Health: "/healthz",
		},
		Middleware: func(m *laravel.Middleware, cfg *config.Config) {
			m.Replace(middleware.TrustHosts{Hosts: trustedHosts(cfg.App.URL, settings)})
			m.Global.Append(web.MiddlewareFunc(referrerPolicy))

			m.API.Append(guard.RequireAPIToken{})
			m.Web.Append(inertia.Middleware{
				Share:     share,
				ErrorPage: "Error",
			})
		},
		Views: resources.Views,

		Drivers:    []db.Driver{sqlite.Driver},
		Migrations: migrations.All,
		Schema:     schema.Dumps,

		Commands: commands.All,
		Jobs:     jobs.All,

		Services: laravel.BuildServices(services.New),
	}
}

func share(r *web.Request) (inertia.Props, error) {
	return inertia.Props{
		"name":   config.From(r).App.Name,
		"status": r.Session().Get("status"),
	}, nil
}

// Room for the largest archive allowed, plus the rest of the form...
func uploads(settings services.Bookmarks) web.Limits {
	return web.Limits{Uploads: int64(settings.MaxUploadMB+1) << 20}
}

// The hosts the app answers to in production: its own address and subdomains, localhost (a
// port-forward, a probe, an agent on the same machine), the other hosts it is reached at, and
// the extra hosts MCP is reached at.
func trustedHosts(appURL string, settings services.Bookmarks) []string {
	hosts := []string{"localhost", "127.0.0.1", "::1"}
	if parsed, err := url.Parse(appURL); err == nil && parsed.Hostname() != "" {
		hosts = append(hosts, "*."+parsed.Hostname(), parsed.Hostname())
	}
	// A request's host is compared without its port or the brackets of an IPv6 address...
	for _, host := range slices.Concat(settings.TrustedHosts, settings.MCPAllowedHosts) {
		hosts = append(hosts, strings.Trim(host, "[]"))
	}

	return hosts
}

// Bookmarked sites must never learn which page linked to them. Requests to the app itself keep
// the referrer, because a failed form redirects "back" to it...
func referrerPolicy(r *web.Request, next web.Next) *web.Response {
	res := next(r)
	if res.Header.Get("Referrer-Policy") == "" {
		res.Header.Set("Referrer-Policy", "same-origin")
	}

	return res
}
