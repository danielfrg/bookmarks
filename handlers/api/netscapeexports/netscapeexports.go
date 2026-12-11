package netscapeexports

import (
	"strings"

	"go.laravel.com/web"

	"app/actions"
)

func Show(r *web.Request) *web.Response {
	export, err := actions.ExportNetscape(r)
	if err != nil {
		return web.Fail(err)
	}

	return web.Attachment("bookmarks.html", strings.NewReader(export))
}
