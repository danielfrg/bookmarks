// Package captures queues a basic capture of a bookmark's page.
package captures

import (
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/queue"
	"go.laravel.com/web"

	"app/handlers/bookmarks"
	"app/jobs"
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

	if _, err := queue.Dispatch(r, jobs.CapturePage{BookmarkID: bookmark.ID}); err != nil {
		return web.Fail(err)
	}
	inertia.Flash(r, "notice", "Capture queued")

	return list.Redirect()
}
