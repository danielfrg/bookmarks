package jobs

import (
	"context"
	"errors"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/queue"

	"app/models"
	"app/services"
	"app/services/archivefiles"
	"app/services/capture"
	"app/services/fetch"
)

// CapturePage saves a basic capture of the bookmark's page as a server archive.
type CapturePage struct {
	BookmarkID int64 `json:"bookmark_id"`
}

func (CapturePage) JobOptions() queue.Options {
	return queue.Options{
		Tries:   3,
		Backoff: []time.Duration{30 * time.Second, time.Minute},
		Timeout: 5 * time.Minute,
	}
}

func (j CapturePage) Handle(ctx context.Context) error {
	bookmark, err := model.Find[models.Bookmark](ctx, j.BookmarkID)
	if db.IsNotFound(err) {
		return nil
	}
	if err != nil {
		return err
	}

	captured, err := capture.Page(ctx, services.From(ctx).Fetcher, bookmark.URL)
	if err != nil {
		return failWhenPermanent(err)
	}

	_, err = archivefiles.Store(ctx, &bookmark, archivefiles.NewArchive{
		Source:      models.SourceServer,
		ContentType: captured.ContentType,
		DisplayName: "Basic capture",
		Contents:    captured.Body,
	})
	if _, tooLarge := errors.AsType[*archivefiles.TooLargeError](err); tooLarge {
		return queue.Fail(err)
	}
	if err != nil {
		return err
	}

	_, err = queue.Dispatch(ctx, ExtractReaderText{BookmarkID: bookmark.ID})

	return err
}

// failWhenPermanent fails the job for good on an error that trying again will not fix.
func failWhenPermanent(err error) error {
	if errors.Is(err, fetch.ErrBlockedAddress) {
		return queue.Fail(err)
	}
	if captureErr, ok := errors.AsType[*capture.Error](err); ok && captureErr.IsPermanent() {
		return queue.Fail(err)
	}

	return err
}
