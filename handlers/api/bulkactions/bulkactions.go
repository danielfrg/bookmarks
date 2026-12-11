package bulkactions

import (
	"go.laravel.com/web"

	"app/actions"
	"app/http/requests"
)

type bulkResult struct {
	Affected int `json:"affected"`
}

func Store(r *web.Request) *web.Response {
	input, err := r.Validate[requests.BulkRequest]()
	if err != nil {
		return web.Fail(err)
	}
	selection, action, err := input.Parts()
	if err != nil {
		return web.Fail(err)
	}

	affected, err := actions.RunBulkAction(r, selection, action)
	if err != nil {
		return web.Fail(err)
	}

	return web.JSON(bulkResult{Affected: affected})
}
