// Package netscapeimports imports a Netscape bookmark file from the settings page.
package netscapeimports

import (
	"go.laravel.com/inertia"
	"go.laravel.com/web"

	"app/actions"
	"app/http/requests"
)

func Store(r *web.Request) *web.Response {
	input, err := r.Validate[requests.NetscapeFile]()
	if err != nil {
		return web.Fail(err)
	}
	contents, err := input.Contents()
	if err != nil {
		return web.Fail(err)
	}

	imported, err := actions.ImportNetscape(r, contents)
	if err != nil {
		return web.Fail(err)
	}
	inertia.Flash(r, "imported", imported)

	return web.Redirect("/settings/import-export")
}
