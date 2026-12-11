package archives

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
	bookmark, err := model.FromRoute[models.Bookmark](r, "bookmark")
	if err != nil {
		return web.Fail(err)
	}

	archives, err := NewestFirst(r, &bookmark)
	if err != nil {
		return web.Fail(err)
	}

	return web.JSON(archives)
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

// NewestFirst is a bookmark's archives as the details list them.
func NewestFirst(ctx context.Context, bookmark *models.Bookmark) ([]resources.Archive, error) {
	archives, err := model.Query[models.Archive]().
		WhereEq("bookmark_id", bookmark.ID).
		OrderByDesc("created_at").
		OrderByDesc("id").
		Get(ctx)
	if err != nil {
		return nil, err
	}

	return resources.NewArchives(archives), nil
}
