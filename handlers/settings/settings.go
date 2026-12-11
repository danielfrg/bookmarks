// Package settings serves the settings page, one section at a time.
package settings

import (
	"net/http"
	"slices"

	"go.laravel.com/head"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"app/actions"
	"app/http/requests"
	"app/http/resources"
	"app/models"
)

const apiSection = "api"

var sections = []string{"general", "metadata", "auto-tagging", "import-export", apiSection}

func Show(r *web.Request) *web.Response {
	section := r.PathValue("section")
	if !slices.Contains(sections, section) {
		return web.Abort(http.StatusNotFound)
	}

	head.Merge(r, head.Head{Title: "Settings"})

	settings, err := models.CurrentSettings(r)
	if err != nil {
		return web.Fail(err)
	}
	props := inertia.Props{
		"section":  section,
		"settings": resources.NewSettings(settings),
	}

	if section == apiSection {
		tokens, err := tokens(r)
		if err != nil {
			return web.Fail(err)
		}
		props["tokens"] = tokens
	}

	return inertia.Render("Settings/Show", props)
}

// Update saves the settings sent from a section, and returns to it.
func Update(r *web.Request) *web.Response {
	section := r.PathValue("section")
	if !slices.Contains(sections, section) {
		return web.Abort(http.StatusNotFound)
	}
	input, err := r.Validate[requests.EditSettings]()
	if err != nil {
		return web.Fail(err)
	}

	if _, err := actions.UpdateSettings(r, input.Changes()); err != nil {
		return web.Fail(err)
	}

	return web.Redirect("/settings/" + section)
}

func tokens(r *web.Request) ([]resources.Token, error) {
	tokens, err := model.Query[models.APIToken]().OrderByDesc("created_at").OrderByDesc("id").Get(r)
	if err != nil {
		return nil, err
	}

	listed := make([]resources.Token, 0, len(tokens))
	for _, token := range tokens {
		listed = append(listed, resources.NewToken(token))
	}

	return listed, nil
}
