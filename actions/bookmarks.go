package actions

import (
	"context"
	"fmt"
	"maps"
	"net/http"
	"slices"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/queue"

	"app/jobs"
	"app/models"
	"app/services/archivefiles"
	"app/services/images"
	"app/services/search"
	"app/support/autotags"
	"app/support/urls"
)

// SavedBookmark is the bookmark a save ended on, with its tags and archives loaded.
type SavedBookmark struct {
	Bookmark models.Bookmark
	// False when the URL was already saved and the changes were merged into that bookmark.
	Created bool
}

// ErrURLTaken means another bookmark already has the URL.
var ErrURLTaken = urlTaken{}

type urlTaken struct{}

func (urlTaken) Error() string   { return "A bookmark with this URL already exists." }
func (urlTaken) StatusCode() int { return http.StatusConflict }

// Capture is whether the server saves a basic capture of the page when a bookmark is saved.
type Capture int

const (
	// Capture a new bookmark, and an existing one that has no archive yet.
	CaptureByServer Capture = iota
	CaptureNothing
)

// SaveBookmark creates the bookmark for url, or merges into the one whose normalized URL matches
// as UpdateBookmark does, and queues the usual background work.
//
// Values are columns of the bookmark: title, description, notes and unread, each left out to keep
// what is there (or, for a new bookmark, the default). A bookmark that comes from somewhere else
// may bring its created_at and updated_at; only a new bookmark takes them. Tags replace the tags
// unless nil, and a new bookmark also gets the tags of the auto-tagging rules its URL matches.
func SaveBookmark(ctx context.Context, url string, values db.Values, tags []string) (SavedBookmark, error) {
	return SaveBookmarkWith(ctx, url, values, tags, CaptureByServer)
}

// SaveBookmarkWith is SaveBookmark with a choice about capturing the page.
func SaveBookmarkWith(ctx context.Context, url string, values db.Values, tags []string, capture Capture) (SavedBookmark, error) {
	saved, err := storeBookmark(ctx, url, values, tags)
	if err != nil {
		return SavedBookmark{}, err
	}

	if err := queueBackgroundWork(ctx, saved, capture); err != nil {
		return SavedBookmark{}, err
	}

	return saved, nil
}

func queueBackgroundWork(ctx context.Context, saved SavedBookmark, capture Capture) error {
	bookmark := saved.Bookmark

	if !saved.Created {
		if capture != CaptureByServer || len(bookmark.Archives) > 0 {
			return nil
		}
		_, err := queue.Dispatch(ctx, jobs.CapturePage{Bookmark: bookmark})

		return err
	}

	if _, err := queue.Dispatch(ctx, jobs.FetchMetadata{Bookmark: bookmark}); err != nil {
		return err
	}
	if capture == CaptureByServer {
		if _, err := queue.Dispatch(ctx, jobs.CapturePage{Bookmark: bookmark}); err != nil {
			return err
		}
	}

	settings, err := models.CurrentSettings(ctx)
	if err != nil || !settings.WaybackEnabled {
		return err
	}
	_, err = queue.Dispatch(ctx, jobs.SaveToWayback{Bookmark: bookmark})

	return err
}

func storeBookmark(ctx context.Context, url string, values db.Values, tags []string) (SavedBookmark, error) {
	settings, err := models.CurrentSettings(ctx)
	if err != nil {
		return SavedBookmark{}, err
	}

	// A new bookmark is unread when the settings say so and the save does not.
	fresh := db.Values{"url": url, "unread": settings.DefaultUnread}
	maps.Copy(fresh, values)

	return db.TransactionValue(ctx, func(ctx context.Context) (SavedBookmark, error) {
		// The unique normalized URL settles a concurrent save of the same URL: the one that
		// loses finds the other's bookmark here, and merges into it.
		bookmark, created, err := model.FirstOrCreate[models.Bookmark](ctx, db.Values{"url_normalized": urls.Normalize(url)}, fresh)
		if err != nil {
			return SavedBookmark{}, err
		}

		if created {
			bookmark, err = withTags(ctx, bookmark, slices.Concat(tags, autotags.Tags(settings.AutoTagRules, url)))
		} else {
			bookmark, err = UpdateBookmark(ctx, bookmark, values, tags)
		}

		return SavedBookmark{Bookmark: bookmark, Created: created}, err
	})
}

// UpdateBookmark is an edit of bookmark: it writes values, replaces the tags unless tags is nil,
// and always refreshes the modified time.
//
// Values are columns of the bookmark, as model.Update takes them, so the fields a request left
// out are skipped. A "url" among them is a string: it is normalized again, and fails with
// ErrURLTaken when another bookmark has it.
func UpdateBookmark(ctx context.Context, bookmark models.Bookmark, values db.Values, tags []string) (models.Bookmark, error) {
	// An edit happens now, whatever dates the values bring; model.Update alone would skip the
	// modified time when nothing else changed.
	edit := db.Values{"updated_at": date.Now(ctx)}
	for column, value := range values {
		if column != "created_at" && column != "updated_at" {
			edit[column] = value
		}
	}

	return db.TransactionValue(ctx, func(ctx context.Context) (models.Bookmark, error) {
		if value, changed := edit["url"]; changed {
			url, ok := value.(string)
			if !ok {
				return models.Bookmark{}, fmt.Errorf("actions: a bookmark's url must be a string, not %T", value)
			}

			normalized := urls.Normalize(url)
			taken, err := model.Query[models.Bookmark]().
				WhereEq("url_normalized", normalized).
				WhereNe("id", bookmark.ID).
				Exists(ctx)
			if err != nil {
				return models.Bookmark{}, err
			}
			if taken {
				return models.Bookmark{}, ErrURLTaken
			}

			edit["url_normalized"] = normalized
		}

		if err := model.Update(ctx, &bookmark, edit); err != nil {
			return models.Bookmark{}, err
		}

		return withTags(ctx, bookmark, tags)
	})
}

// DeleteBookmark deletes bookmark with its tag links, its archives (rows and files) and its search index row.
func DeleteBookmark(ctx context.Context, bookmark models.Bookmark) error {
	if err := model.Load(ctx, &bookmark, "archives"); err != nil {
		return err
	}
	id, preview, archives := bookmark.ID, bookmark.PreviewFile, bookmark.Archives

	err := db.Transaction(ctx, func(ctx context.Context) error {
		if err := model.Delete(ctx, &bookmark); err != nil {
			return err
		}

		return search.Remove(ctx, id)
	})
	if err != nil {
		return err
	}

	// Only once the rows are gone for good...
	for _, archive := range archives {
		if err := archivefiles.Remove(ctx, archive.FileName); err != nil {
			return err
		}
	}
	if err := archivefiles.RemoveDirectory(ctx, id); err != nil {
		return err
	}

	if preview == nil {
		return nil
	}

	return images.RemovePreviewIfUnused(ctx, *preview)
}

// withTags syncs the tags when given, then brings the search index up to date.
func withTags(ctx context.Context, bookmark models.Bookmark, names []string) (models.Bookmark, error) {
	if names != nil {
		ids := []int64{}
		for _, name := range models.NormalizeTagNames(names...) {
			tag, _, err := model.FirstOrCreate[models.Tag](ctx, db.Values{"name": name}, nil)
			if err != nil {
				return models.Bookmark{}, err
			}
			ids = append(ids, tag.ID)
		}

		if _, err := model.Sync(ctx, &bookmark, "tags", ids); err != nil {
			return models.Bookmark{}, err
		}
	}

	if err := search.Index(ctx, bookmark.ID); err != nil {
		return models.Bookmark{}, err
	}

	if err := model.Load(ctx, &bookmark, "tags", "archives"); err != nil {
		return models.Bookmark{}, err
	}

	return bookmark, nil
}
