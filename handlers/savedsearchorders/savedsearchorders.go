// Package savedsearchorders changes the order saved searches are listed in.
package savedsearchorders

import (
	"go.laravel.com/web"

	"app/actions"
	"app/http/requests"
)

func Store(r *web.Request) *web.Response {
	input, err := r.Validate[requests.SavedSearchOrder]()
	if err != nil {
		return web.Fail(err)
	}

	if err := actions.ReorderSavedSearches(r, input.IDs); err != nil {
		return web.Fail(err)
	}

	return web.Redirect("/saved")
}
