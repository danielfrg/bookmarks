package archives

import (
	"go.laravel.com/model"
	"go.laravel.com/web"

	"app/actions"
	"app/http/requests"
	"app/http/resources"
	"app/models"
)

func Index(r *web.Request) *web.Response {
	bookmark, err := model.FromRoute[models.Bookmark](r, "bookmark")
	if err != nil {
		return web.Fail(err)
	}

	archives, err := model.Query[models.Archive]().
		WhereEq("bookmark_id", bookmark.ID).
		Scope(models.NewestFirst).
		Get(r)
	if err != nil {
		return web.Fail(err)
	}

	return web.JSON(resources.NewArchives(archives))
}

func Store(r *web.Request) *web.Response {
	bookmark, err := model.FromRoute[models.Bookmark](r, "bookmark")
	if err != nil {
		return web.Fail(err)
	}

	input, err := r.Validate[requests.ArchiveUpload]()
	if err != nil {
		return web.Fail(err)
	}
	upload, err := input.Archive()
	if err != nil {
		return web.Fail(err)
	}

	archive, err := actions.AddArchive(r, &bookmark, upload)
	if err != nil {
		return web.Fail(err)
	}

	return web.Created(resources.NewArchive(archive))
}

func Destroy(r *web.Request) *web.Response {
	archive, err := model.FromRoute[models.Archive](r, "archive")
	if err != nil {
		return web.Fail(err)
	}

	if err := actions.DeleteArchive(r, &archive); err != nil {
		return web.Fail(err)
	}

	return web.NoContent()
}
