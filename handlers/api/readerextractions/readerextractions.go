package readerextractions

import (
	"net/http"

	"go.laravel.com/model"
	"go.laravel.com/queue"
	"go.laravel.com/web"

	"app/jobs"
	"app/models"
)

// Store requests that the bookmark's reader text be extracted again; it happens in the background.
func Store(r *web.Request) *web.Response {
	bookmark, err := model.FromRoute[models.Bookmark](r, "bookmark")
	if err != nil {
		return web.Fail(err)
	}

	if _, err := queue.Dispatch(r, jobs.ExtractReaderText{BookmarkID: bookmark.ID}); err != nil {
		return web.Fail(err)
	}

	return web.NoContent().WithStatus(http.StatusAccepted)
}
