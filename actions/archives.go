package actions

import (
	"context"

	"go.laravel.com/model"
	"go.laravel.com/queue"

	"app/jobs"
	"app/models"
	"app/services/archivefiles"
)

// AddArchive stores the file gzipped on disk, records it, and queues the extraction of its reader text.
func AddArchive(ctx context.Context, bookmark *models.Bookmark, archive archivefiles.NewArchive) (models.Archive, error) {
	stored, err := archivefiles.Store(ctx, bookmark, archive)
	if err != nil {
		return models.Archive{}, err
	}

	if _, err := queue.Dispatch(ctx, jobs.ExtractReaderText{BookmarkID: bookmark.ID}); err != nil {
		return models.Archive{}, err
	}

	return stored, nil
}

// DeleteArchive removes the archive and its file.
func DeleteArchive(ctx context.Context, archive *models.Archive) error {
	if err := model.Delete(ctx, archive); err != nil {
		return err
	}

	if err := archivefiles.Remove(ctx, archive.FileName); err != nil {
		return err
	}

	return archivefiles.RemoveDirectory(ctx, archive.BookmarkID)
}
