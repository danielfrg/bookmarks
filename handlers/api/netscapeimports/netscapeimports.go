package netscapeimports

import (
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

	return web.JSON(imported)
}
