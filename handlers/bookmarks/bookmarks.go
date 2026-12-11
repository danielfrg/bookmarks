// Package bookmarks serves the list page and the web UI's changes to bookmarks.
package bookmarks

import (
	"context"
	"errors"

	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"app/actions"
	"app/http/requests"
	"app/http/resources"
	"app/models"
	"app/services/search"
)

func Index(r *web.Request) *web.Response {
	list, err := requests.ListQueryFrom(r)
	if err != nil {
		return web.Fail(err)
	}

	matching, err := list.Search(r)
	invalid, unreadable := errors.AsType[*search.InvalidQuery](err)
	switch {
	case db.IsNotFound(err):
		inertia.Flash(r, "notice", "That saved search no longer exists.")
		list.Saved = nil

		return list.Redirect()
	case err != nil && !unreadable:
		return web.Fail(err)
	}

	// A search that could not be read finds nothing, rather than everything...
	var total int
	var searchError *string
	if unreadable {
		searchError = &invalid.Message
	} else if total, err = matching.Count(r); err != nil {
		return web.Fail(err)
	}

	settings, err := models.CurrentSettings(r)
	if err != nil {
		return web.Fail(err)
	}
	pageSize := max(int(settings.ItemsPerPage), 1)

	lastPage := max((total+pageSize-1)/pageSize, 1)
	if list.Page > lastPage {
		list.Page = lastPage

		return list.Redirect()
	}

	viewing, err := open(r, list.View)
	if err != nil {
		return web.Fail(err)
	}
	editing, err := open(r, list.Edit)
	if err != nil {
		return web.Fail(err)
	}
	draft, err := draftOf(r, list, settings)
	if err != nil {
		return web.Fail(err)
	}
	reading, err := read(r, list.Read)
	if err != nil {
		return web.Fail(err)
	}

	offset := (list.Page - 1) * pageSize

	return inertia.Render("Bookmarks/Index", inertia.Props{
		"filters": list.Filters(),
		"bookmarks": inertia.Lazy(func(ctx context.Context) ([]resources.Bookmark, error) {
			return pageOf(ctx, matching, total, pageSize, offset)
		}),
		"total":          total,
		"page_size":      pageSize,
		"search_error":   searchError,
		"tags":           inertia.Lazy(allTags),
		"saved_searches": inertia.Lazy(savedSearches),
		"viewing":        viewing,
		"editing":        editing,
		"draft":          draft,
		"reading":        reading,
	})
}

func Store(r *web.Request) *web.Response {
	list, err := requests.ListQueryFrom(r)
	if err != nil {
		return web.Fail(err)
	}
	input, err := r.Validate[requests.NewBookmark]()
	if err != nil {
		return web.Fail(err)
	}

	saved, err := actions.SaveBookmark(r, input.URL, input.Values(), input.Tags)
	if err != nil {
		return web.Fail(err)
	}

	details := list.WithoutDialog()
	details.View = &saved.Bookmark.ID

	return details.Redirect()
}

func Update(r *web.Request) *web.Response {
	bookmark, err := model.FromRoute[models.Bookmark](r, "bookmark")
	if err != nil {
		return web.Fail(err)
	}
	list, err := requests.ListQueryFrom(r)
	if err != nil {
		return web.Fail(err)
	}
	input, err := r.Validate[requests.EditBookmark]()
	if err != nil {
		return web.Fail(err)
	}

	_, err = actions.UpdateBookmark(r, bookmark, input.Values(), input.Tags)
	if errors.Is(err, actions.ErrURLTaken) {
		return web.Invalid("url", "A bookmark with this URL already exists.")
	}
	if err != nil {
		return web.Fail(err)
	}

	return list.Redirect()
}

func Destroy(r *web.Request) *web.Response {
	bookmark, err := model.FromRoute[models.Bookmark](r, "bookmark")
	if err != nil {
		return web.Fail(err)
	}
	list, err := requests.ListQueryFrom(r)
	if err != nil {
		return web.Fail(err)
	}

	if err := actions.DeleteBookmark(r, bookmark); err != nil {
		return web.Fail(err)
	}

	return list.Redirect()
}

func pageOf(ctx context.Context, matching search.Search, total, pageSize, offset int) ([]resources.Bookmark, error) {
	if total == 0 {
		return []resources.Bookmark{}, nil
	}

	hits, err := matching.Hits(ctx, pageSize, offset)
	if err != nil {
		return nil, err
	}

	page := make([]resources.Bookmark, 0, len(hits))
	for _, hit := range hits {
		page = append(page, resources.NewBookmark(hit.Bookmark))
	}

	return page, nil
}

func allTags(ctx context.Context) ([]resources.Tag, error) {
	tags, err := model.Query[models.Tag]().WithCount("bookmarks").OrderBy("name").Get(ctx)
	if err != nil {
		return nil, err
	}

	return resources.NewTags(tags), nil
}

func savedSearches(ctx context.Context) ([]resources.SavedSearch, error) {
	saved, err := model.Query[models.SavedSearch]().Scope(models.InListOrder).Get(ctx)
	if err != nil {
		return nil, err
	}

	return resources.NewSavedSearches(saved), nil
}
