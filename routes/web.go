package routes

import (
	"net/http"

	"go.laravel.com/routing"
	"go.laravel.com/web"

	"app/handlers/api/netscapeexports"
	"app/handlers/archives"
	"app/handlers/bookmarks"
	"app/handlers/bulkactions"
	"app/handlers/captures"
	"app/handlers/netscapeimports"
	"app/handlers/readerextractions"
	"app/handlers/savedsearches"
	"app/handlers/savedsearchorders"
	"app/handlers/settings"
	"app/handlers/tags"
	"app/handlers/tokens"
)

func Web(route *routing.Router, uploads web.Limits) {
	route.Get("/", bookmarks.Index)
	route.Post("/bookmarks", bookmarks.Store)
	route.Post("/bookmarks/bulk", bulkactions.Store)
	route.Patch("/bookmarks/{bookmark}", bookmarks.Update)
	route.Delete("/bookmarks/{bookmark}", bookmarks.Destroy)
	route.Post("/bookmarks/{bookmark}/archives", archives.Store).Limits(uploads)
	route.Delete("/archives/{archive}", archives.Destroy)
	route.Post("/bookmarks/{bookmark}/capture", captures.Store)
	route.Post("/bookmarks/{bookmark}/reader/extract", readerextractions.Store)

	route.Get("/tags", tags.Index)
	route.Patch("/tags/{tag}", tags.Update)
	route.Delete("/tags/{tag}", tags.Destroy)

	route.Get("/saved", savedsearches.Index)
	route.Post("/saved-searches", savedsearches.Store)
	route.Post("/saved-searches/reorder", savedsearchorders.Store)
	route.Put("/saved-searches/{saved_search}", savedsearches.Update)
	route.Delete("/saved-searches/{saved_search}", savedsearches.Destroy)
	route.Redirect("/settings", "/settings/general")
	route.Get("/settings/{section}", settings.Show)
	route.Patch("/settings/{section}", settings.Update)
	route.Post("/import/netscape", netscapeimports.Store).Limits(uploads)
	route.Get("/export/netscape", netscapeexports.Show)
	route.Post("/tokens", tokens.Store)
	route.Delete("/tokens/{api_token}", tokens.Destroy)

	route.Fallback(func(*web.Request) *web.Response {
		return web.Abort(http.StatusNotFound)
	})
}
