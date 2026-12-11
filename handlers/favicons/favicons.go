package favicons

import (
	"go.laravel.com/web"

	"app/services"
	"app/services/images"
)

func Show(r *web.Request) *web.Response {
	return images.Serve(services.From(r).Bookmarks.FaviconsDir(), r.PathValue("name"))
}
