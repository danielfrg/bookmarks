package routes

import (
	"go.laravel.com/routing"
	"go.laravel.com/web"

	"app/handlers/api/archives"
	"app/handlers/api/bookmarkchecks"
	"app/handlers/api/bookmarks"
	"app/handlers/api/bulkactions"
	"app/handlers/api/captures"
	"app/handlers/api/netscapeexports"
	"app/handlers/api/netscapeimports"
	"app/handlers/api/readerextractions"
	"app/handlers/api/readertexts"
	"app/handlers/api/savedsearches"
	"app/handlers/api/savedsearchorders"
	"app/handlers/api/settings"
	"app/handlers/api/tags"
)

func API(route *routing.Router, uploads web.Limits) {
	route.Get("/bookmarks", bookmarks.Index)
	route.Post("/bookmarks", bookmarks.Store)
	route.Get("/bookmarks/check", bookmarkchecks.Show)
	route.Post("/bookmarks/bulk", bulkactions.Store)
	route.Get("/bookmarks/{bookmark}", bookmarks.Show)
	route.Patch("/bookmarks/{bookmark}", bookmarks.Update)
	route.Delete("/bookmarks/{bookmark}", bookmarks.Destroy)
	route.Get("/bookmarks/{bookmark}/archives", archives.Index)
	route.Post("/bookmarks/{bookmark}/archives", archives.Store).Limits(uploads)
	route.Delete("/archives/{archive}", archives.Destroy)
	route.Post("/bookmarks/{bookmark}/capture", captures.Store)
	route.Post("/bookmarks/{bookmark}/reader/extract", readerextractions.Store)
	route.Get("/bookmarks/{bookmark}/reader", readertexts.Show)

	route.Get("/tags", tags.Index)
	route.Patch("/tags/{tag}", tags.Update)
	route.Delete("/tags/{tag}", tags.Destroy)

	route.Get("/saved-searches", savedsearches.Index)
	route.Post("/saved-searches", savedsearches.Store)
	route.Post("/saved-searches/reorder", savedsearchorders.Store)
	route.Get("/saved-searches/{saved_search}", savedsearches.Show)
	route.Put("/saved-searches/{saved_search}", savedsearches.Update)
	route.Delete("/saved-searches/{saved_search}", savedsearches.Destroy)

	route.Get("/settings", settings.Show)
	route.Patch("/settings", settings.Update)

	route.Post("/import/netscape", netscapeimports.Store).Limits(uploads)
	route.Get("/export/netscape", netscapeexports.Show)
}
