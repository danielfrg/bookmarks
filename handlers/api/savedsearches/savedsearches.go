package savedsearches

import (
	"context"

	"go.laravel.com/model"
	"go.laravel.com/web"

	"app/actions"
	"app/http/requests"
	"app/http/resources"
	"app/models"
)

func Index(r *web.Request) *web.Response {
	saved, err := InOrder(r)
	if err != nil {
		return web.Fail(err)
	}

	return web.JSON(saved)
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

	saved, err := actions.CreateSavedSearch(r, attributes)
	if err != nil {
		return web.Fail(err)
	}

	return web.Created(resources.NewSavedSearch(saved))
}

func Show(r *web.Request) *web.Response {
	saved, err := model.FromRoute[models.SavedSearch](r, "saved_search")
	if err != nil {
		return web.Fail(err)
	}

	return web.JSON(resources.NewSavedSearch(saved))
}

func Update(r *web.Request) *web.Response {
	saved, err := model.FromRoute[models.SavedSearch](r, "saved_search")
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

	saved, err = actions.UpdateSavedSearch(r, saved, attributes)
	if err != nil {
		return web.Fail(err)
	}

	return web.JSON(resources.NewSavedSearch(saved))
}

func Destroy(r *web.Request) *web.Response {
	saved, err := model.FromRoute[models.SavedSearch](r, "saved_search")
	if err != nil {
		return web.Fail(err)
	}

	if err := model.Delete(r, &saved); err != nil {
		return web.Fail(err)
	}

	return web.NoContent()
}

// InOrder is every saved search in display order.
func InOrder(ctx context.Context) ([]resources.SavedSearch, error) {
	saved, err := model.Query[models.SavedSearch]().OrderBy("sort_order").OrderBy("id").Get(ctx)
	if err != nil {
		return nil, err
	}

	return resources.NewSavedSearches(saved), nil
}
