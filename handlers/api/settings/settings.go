package settings

import (
	"go.laravel.com/web"

	"app/actions"
	"app/http/requests"
	"app/http/resources"
	"app/models"
)

func Show(r *web.Request) *web.Response {
	settings, err := models.CurrentSettings(r)
	if err != nil {
		return web.Fail(err)
	}

	return web.JSON(resources.NewSettings(settings))
}

func Update(r *web.Request) *web.Response {
	input, err := r.Validate[requests.EditSettings]()
	if err != nil {
		return web.Fail(err)
	}

	settings, err := actions.UpdateSettings(r, input.Changes())
	if err != nil {
		return web.Fail(err)
	}

	return web.JSON(resources.NewSettings(settings))
}
