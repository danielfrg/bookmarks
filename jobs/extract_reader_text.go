package jobs

import (
	"context"
	"errors"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/queue"

	"app/models"
	"app/services/archivefiles"
	"app/services/reader"
	"app/services/search"
)

// ExtractReaderText extracts reader text from the bookmark's newest readable archive. Content
// that cannot be extracted is recorded as failed, and is not tried again.
type ExtractReaderText struct {
	BookmarkID int64 `json:"bookmark_id"`
}

func (ExtractReaderText) JobOptions() queue.Options {
	return queue.Options{
		Tries:   3,
		Backoff: []time.Duration{30 * time.Second, time.Minute},
		Timeout: 5 * time.Minute,
	}
}

func (j ExtractReaderText) Handle(ctx context.Context) error {
	bookmark, found, err := j.bookmark(ctx)
	if err != nil || !found {
		return err
	}

	archive := bookmark.LatestReadableArchive()
	if archive == nil {
		return storeReaderText(ctx, bookmark.ID, models.ReaderText{Status: models.ReaderNone})
	}

	text, err := extract(ctx, archive, bookmark.URL)
	if err != nil {
		return err
	}

	// Another extraction may have run for a newer archive meanwhile; never overwrite its text
	// with older content...
	current, found, err := j.bookmark(ctx)
	if err != nil || !found {
		return err
	}
	if latest := current.LatestReadableArchive(); latest == nil || latest.ID != archive.ID {
		return nil
	}

	return storeReaderText(ctx, current.ID, text)
}

func (j ExtractReaderText) bookmark(ctx context.Context) (models.Bookmark, bool, error) {
	bookmark, err := model.Query[models.Bookmark]().Scope(models.Detailed).Find(ctx, j.BookmarkID)
	if db.IsNotFound(err) {
		return models.Bookmark{}, false, nil
	}

	return bookmark, err == nil, err
}

// extract is what the archive's file gives, to store as the bookmark's reader text.
func extract(ctx context.Context, archive *models.Archive, url string) (models.ReaderText, error) {
	failed := func(reason string) models.ReaderText {
		return models.ReaderText{ArchiveID: &archive.ID, Status: models.ReaderFailed, Error: reason}
	}

	contents, found, err := archivefiles.Read(ctx, archive.FileName)
	if err != nil {
		return models.ReaderText{}, err
	}
	if !found {
		return failed("archive file could not be read"), nil
	}

	text, err := reader.Extract(archive.ContentType, contents, url)
	switch {
	case errors.Is(err, reader.ErrNoContent), errors.Is(err, reader.ErrUnsupported):
		return failed(err.Error()), nil
	case err != nil:
		return failed("text could not be extracted"), nil
	}

	return models.ReaderText{
		ArchiveID: &archive.ID,
		Status:    models.ReaderOK,
		Title:     text.Title,
		Markdown:  text.Markdown,
		WordCount: int64(text.WordCount),
	}, nil
}

// storeReaderText replaces the bookmark's reader text, its status, and its search index row together.
func storeReaderText(ctx context.Context, bookmarkID int64, text models.ReaderText) error {
	return db.Transaction(ctx, func(ctx context.Context) error {
		_, err := model.Query[models.ReaderText]().WhereEq("bookmark_id", bookmarkID).Delete(ctx)
		if err != nil {
			return err
		}

		text.BookmarkID = bookmarkID
		text.ExtractedAt = date.Now(ctx)
		if err := model.Create(ctx, &text); err != nil {
			return err
		}

		// Not an edit of the bookmark: its modified time stays...
		_, err = db.Table("bookmarks").WhereEq("id", bookmarkID).Update(ctx, db.Values{"reader_status": text.Status})
		if err != nil {
			return err
		}

		return search.Index(ctx, bookmarkID)
	})
}
