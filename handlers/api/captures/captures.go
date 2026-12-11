package captures

import (
	"net/http"

	"go.laravel.com/model"
	"go.laravel.com/queue"
	"go.laravel.com/web"

	"app/jobs"
	"app/models"
)

// Store requests a new basic capture of the bookmark's page; it happens in the background.
func Store(r *web.Request) *web.Response {
	bookmark, err := model.FromRoute[models.Bookmark](r, "bookmark")
	if err != nil {
		return web.Fail(err)
	}

	if _, err := queue.Dispatch(r, jobs.CapturePage{BookmarkID: bookmark.ID}); err != nil {
		return web.Fail(err)
	}

	return web.NoContent().WithStatus(http.StatusAccepted)
}
