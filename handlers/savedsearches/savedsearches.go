// Package savedsearches serves the saved searches page and its changes.
package savedsearches

import (
	"go.laravel.com/head"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"app/actions"
	"app/http/requests"
	"app/http/resources"
	"app/models"
)

func Index(r *web.Request) *web.Response {
	head.Merge(r, head.Head{Title: "Saved searches"})

	savedSearches, err := model.Query[models.SavedSearch]().Scope(models.InListOrder).Get(r)
	if err != nil {
		return web.Fail(err)
	}

	tagNames, err := model.Query[models.Tag]().OrderBy("name").Pluck[string](r, "name")
	if err != nil {
		return web.Fail(err)
	}
	if tagNames == nil {
		tagNames = []string{}
	}

	return inertia.Render("SavedSearches/Index", inertia.Props{
		"saved_searches": resources.NewSavedSearches(savedSearches),
		"tag_names":      tagNames,
	})
}

func Store(r *web.Request) *web.Response {
	input, err := r.Validate[requests.SavedSearch]()
	if err != nil {
		return web.Fail(err)
	}
	attributes, err := input.Attributes()
	if err != nil {
		return web.Fail(err)
	}

	if _, err := actions.CreateSavedSearch(r, attributes); err != nil {
		return web.Fail(err)
	}

	return web.Redirect("/saved")
}

func Update(r *web.Request) *web.Response {
	savedSearch, err := model.FromRoute[models.SavedSearch](r, "saved_search")
	if err != nil {
		return web.Fail(err)
	}
	input, err := r.Validate[requests.SavedSearch]()
	if err != nil {
		return web.Fail(err)
	}
	attributes, err := input.Attributes()
	if err != nil {
		return web.Fail(err)
	}

	if _, err := actions.UpdateSavedSearch(r, savedSearch, attributes); err != nil {
		return web.Fail(err)
	}

	return web.Redirect("/saved")
}

func Destroy(r *web.Request) *web.Response {
	savedSearch, err := model.FromRoute[models.SavedSearch](r, "saved_search")
	if err != nil {
		return web.Fail(err)
	}

	if err := model.Delete(r, &savedSearch); err != nil {
		return web.Fail(err)
	}

	return web.Redirect("/saved")
}
