// Package netscapeexports downloads every bookmark as a Netscape bookmark file, for the web UI
// and the API alike.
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
