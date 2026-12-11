// Package archives adds and removes a bookmark's archives from the web UI.
package archives

import (
	"go.laravel.com/model"
	"go.laravel.com/web"

	"app/actions"
	"app/handlers/bookmarks"
	"app/http/requests"
	"app/models"
)

func Store(r *web.Request) *web.Response {
	bookmark, err := model.FromRoute[models.Bookmark](r, "bookmark")
	if err != nil {
		return web.Fail(err)
	}
	list, err := bookmarks.ListQueryFrom(r)
	if err != nil {
		return web.Fail(err)
	}
	input, err := r.Validate[requests.ArchiveUpload]()
	if err != nil {
		return web.Fail(err)
	}

	archive, err := input.Archive()
	if err != nil {
		return web.Fail(err)
	}
	if _, err := actions.AddArchive(r, &bookmark, archive); err != nil {
		return web.Fail(err)
	}

	return list.Redirect()
}

func Destroy(r *web.Request) *web.Response {
	archive, err := model.FromRoute[models.Archive](r, "archive")
	if err != nil {
		return web.Fail(err)
	}
	list, err := bookmarks.ListQueryFrom(r)
	if err != nil {
		return web.Fail(err)
	}

	if err := actions.DeleteArchive(r, &archive); err != nil {
		return web.Fail(err)
	}

	return list.Redirect()
}
