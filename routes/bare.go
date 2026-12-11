package routes

import (
	"go.laravel.com/config"
	"go.laravel.com/routing"

	"app/handlers/archivedownloads"
	"app/handlers/archivefiles"
	"app/handlers/favicons"
	"app/handlers/health"
	"app/handlers/mcpmessages"
	"app/handlers/previews"
	"app/http/guard"
)

// Bare holds the routes outside the web and API groups: no session, no CSRF, no prefix.
func Bare(route *routing.Router, cfg *config.Config) {
	route.Get("/readyz", health.Ready)

	// Stored files, served to the browser as untrusted content.
	route.Get("/archives/{archive}", archivefiles.Show)
	route.Get("/archives/{archive}/download", archivedownloads.Show)
	route.Get("/favicons/{name}", favicons.Show)
	route.Get("/previews/{name}", previews.Show)

	// For agents, not browsers.
	route.Middleware(guard.ProtectMCP{}).Post("/mcp", mcpmessages.Store)
}
