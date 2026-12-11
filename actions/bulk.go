package actions

import (
	"context"
	"slices"

	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/queue"

	"app/jobs"
	"app/models"
	"app/services/search"
)

// BulkAction is what to do to each selected bookmark.
type BulkAction struct {
	Kind BulkKind
	// The (normalized) tags to add or remove, for BulkTag and BulkUntag.
	Tags []string
}

type BulkKind string

const (
	BulkMarkRead   BulkKind = "mark_read"
	BulkMarkUnread BulkKind = "mark_unread"
	BulkTag        BulkKind = "tag"
	BulkUntag      BulkKind = "untag"
	BulkDelete     BulkKind = "delete"
	// Fetch the page's title, description, favicon and preview again.
	BulkRefreshMetadata BulkKind = "refresh_metadata"
	// Save a new basic capture.
	BulkCapture BulkKind = "capture"
	// Extract the reader text again.
	BulkExtract BulkKind = "extract"
)

// BulkSelection is which bookmarks: the listed ones, or everything a search matches.
type BulkSelection struct {
	IDs      []int64
	Matching *search.Search
}

// RunBulkAction applies action to the selection and returns how many bookmarks it affected. Ids
// that do not exist are skipped.
func RunBulkAction(ctx context.Context, selection BulkSelection, action BulkAction) (int, error) {
	return db.TransactionValue(ctx, func(ctx context.Context) (int, error) {
		// Collected before any change, so the action cannot disturb the selection...
		ids := selection.IDs
		if selection.Matching != nil {
			matching, err := selection.Matching.IDs(ctx)
			if err != nil {
				return 0, err
			}
			ids = matching
		}

		affected := 0
		for _, id := range ids {
			bookmark, err := model.Query[models.Bookmark]().Scope(models.Detailed).Find(ctx, id)
			if db.IsNotFound(err) {
				continue
			}
			if err != nil {
				return 0, err
			}

			if err := applyBulkAction(ctx, bookmark, action); err != nil {
				return 0, err
			}
			affected++
		}

		return affected, nil
	})
}

func applyBulkAction(ctx context.Context, bookmark models.Bookmark, action BulkAction) error {
	var changes BookmarkChanges

	switch action.Kind {
	case BulkDelete:
		return DeleteBookmark(ctx, bookmark)
	case BulkRefreshMetadata:
		_, err := queue.Dispatch(ctx, jobs.FetchMetadata{BookmarkID: bookmark.ID})

		return err
	case BulkCapture:
		_, err := queue.Dispatch(ctx, jobs.CapturePage{BookmarkID: bookmark.ID})

		return err
	case BulkExtract:
		_, err := queue.Dispatch(ctx, jobs.ExtractReaderText{BookmarkID: bookmark.ID})

		return err
	case BulkMarkRead:
		changes.Unread = new(false)
	case BulkMarkUnread:
		changes.Unread = new(true)
	case BulkTag:
		tags := append(bookmark.TagNames(), action.Tags...)
		changes.Tags = &tags
	case BulkUntag:
		tags := slices.DeleteFunc(bookmark.TagNames(), func(name string) bool {
			return slices.Contains(action.Tags, name)
		})
		changes.Tags = &tags
	}

	_, err := UpdateBookmark(ctx, bookmark, nil, changes)

	return err
}
