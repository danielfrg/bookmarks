// Package tokens creates and revokes API tokens from the settings page.
package tokens

import (
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"app/actions"
	"app/http/requests"
	"app/models"
)

func Store(r *web.Request) *web.Response {
	input, err := r.Validate[requests.NewToken]()
	if err != nil {
		return web.Fail(err)
	}

	created, err := actions.CreateToken(r, input.Name)
	if err != nil {
		return web.Fail(err)
	}

	// The only time the token itself leaves the server: once, with the next page...
	inertia.Flash(r, "created_token", map[string]string{
		"name":  created.Token.Name,
		"token": created.Plaintext,
	})

	return web.Redirect("/settings/api")
}

func Destroy(r *web.Request) *web.Response {
	token, err := model.FromRoute[models.APIToken](r, "api_token")
	if err != nil {
		return web.Fail(err)
	}

	if err := model.Delete(r, &token); err != nil {
		return web.Fail(err)
	}

	return web.Redirect("/settings/api")
}
