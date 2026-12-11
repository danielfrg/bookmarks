package jobs

import (
	"cmp"
	"context"
	"errors"
	"log/slog"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/queue"

	"app/models"
	"app/services"
	"app/services/fetch"
	"app/services/images"
	"app/services/metadata"
	"app/services/search"
)

// FetchMetadata fills an empty title and description from the page, then downloads its favicon
// and preview image. A background job is not an edit: the bookmark's modified time is left alone.
type FetchMetadata struct {
	BookmarkID int64 `json:"bookmark_id"`
}

func (FetchMetadata) JobOptions() queue.Options {
	return queue.Options{
		Tries:   3,
		Backoff: []time.Duration{30 * time.Second, time.Minute},
	}
}

func (j FetchMetadata) Handle(ctx context.Context) error {
	// Deleted since it was queued: nothing to do.
	bookmark, err := model.Find[models.Bookmark](ctx, j.BookmarkID)
	if db.IsNotFound(err) {
		return nil
	}
	if err != nil {
		return err
	}

	fetcher := services.From(ctx).Fetcher
	page, err := metadata.Fetch(ctx, fetcher, bookmark.URL)
	if errors.Is(err, fetch.ErrBlockedAddress) {
		return queue.Fail(err)
	}
	if err != nil {
		return err
	}

	// A background job is not an edit, so these writes go around the model: it would refresh
	// the modified time...
	row := db.Table("bookmarks").WhereEq("id", bookmark.ID)
	_, err = row.Update(ctx, db.Values{
		"title":       cmp.Or(bookmark.Title, page.Title),
		"description": cmp.Or(bookmark.Description, page.Description),
	})
	if err != nil {
		return err
	}
	if err := search.Index(ctx, bookmark.ID); err != nil {
		return err
	}

	favicon, preview, err := j.downloadImages(ctx, fetcher, bookmark, page)
	if err != nil {
		return err
	}
	_, err = row.Update(ctx, db.Values{"favicon_file": favicon, "preview_file": preview})
	if err != nil {
		return err
	}

	old := bookmark.PreviewFile
	if old == nil || (preview != nil && *preview == *old) {
		return nil
	}

	return images.RemovePreviewIfUnused(ctx, *old)
}

// The images are extras: a failure is logged, and the job is still done. An image that was not
// downloaded leaves the one the bookmark has.
func (j FetchMetadata) downloadImages(ctx context.Context, fetcher *fetch.Fetcher, bookmark models.Bookmark, page metadata.Metadata) (favicon, preview *string, err error) {
	settings, err := models.CurrentSettings(ctx)
	if err != nil {
		return nil, nil, err
	}
	config := services.From(ctx).Bookmarks

	favicon, preview = bookmark.FaviconFile, bookmark.PreviewFile

	if config.FaviconProvider != "" && settings.FaviconsEnabled {
		name, err := images.DownloadFavicon(ctx, fetcher, config.FaviconProvider, bookmark.URL, config.FaviconsDir())
		if err != nil {
			slog.WarnContext(ctx, "favicon not downloaded", "bookmark", bookmark.ID, "error", err)
		} else {
			favicon = &name
		}
	}

	if page.PreviewImageURL != "" && settings.PreviewsEnabled {
		name, err := images.DownloadPreview(ctx, fetcher, page.PreviewImageURL, config.PreviewsDir())
		if err != nil {
			slog.WarnContext(ctx, "preview not downloaded", "bookmark", bookmark.ID, "error", err)
		} else {
			preview = &name
		}
	}

	return favicon, preview, nil
}
