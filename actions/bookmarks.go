package actions

import (
	"context"
	"net/http"
	"time"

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

// BookmarkChanges are the fields a caller may set; nil leaves the field as it is.
type BookmarkChanges struct {
	Title       *string
	Description *string
	Notes       *string
	Tags        *[]string
	Unread      *bool
	// When it was added and last modified, for a bookmark that comes from somewhere else. Only a
	// new bookmark takes them.
	CreatedAt *time.Time
	UpdatedAt *time.Time
}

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

// SaveBookmark creates the bookmark for url, or applies changes to the one whose normalized URL
// matches, and queues the usual background work.
func SaveBookmark(ctx context.Context, url string, changes BookmarkChanges) (SavedBookmark, error) {
	return SaveBookmarkWith(ctx, url, changes, CaptureByServer)
}

// SaveBookmarkWith is SaveBookmark with a choice about capturing the page.
func SaveBookmarkWith(ctx context.Context, url string, changes BookmarkChanges, capture Capture) (SavedBookmark, error) {
	saved, err := storeBookmark(ctx, url, changes)
	if err != nil {
		return SavedBookmark{}, err
	}

	if err := queueBackgroundWork(ctx, saved, capture); err != nil {
		return SavedBookmark{}, err
	}

	return saved, nil
}

func queueBackgroundWork(ctx context.Context, saved SavedBookmark, capture Capture) error {
	id := saved.Bookmark.ID

	if !saved.Created {
		if capture != CaptureByServer || len(saved.Bookmark.Archives) > 0 {
			return nil
		}
		_, err := queue.Dispatch(ctx, jobs.CapturePage{BookmarkID: id})

		return err
	}

	if _, err := queue.Dispatch(ctx, jobs.FetchMetadata{BookmarkID: id}); err != nil {
		return err
	}
	if capture == CaptureByServer {
		if _, err := queue.Dispatch(ctx, jobs.CapturePage{BookmarkID: id}); err != nil {
			return err
		}
	}

	settings, err := models.CurrentSettings(ctx)
	if err != nil || !settings.WaybackEnabled {
		return err
	}
	_, err = queue.Dispatch(ctx, jobs.SaveToWayback{BookmarkID: id})

	return err
}

func storeBookmark(ctx context.Context, url string, changes BookmarkChanges) (SavedBookmark, error) {
	normalized := urls.Normalize(url)

	merge := func() (SavedBookmark, bool, error) {
		existing, err := model.Query[models.Bookmark]().WhereEq("url_normalized", normalized).First(ctx)
		if db.IsNotFound(err) {
			return SavedBookmark{}, false, nil
		}
		if err != nil {
			return SavedBookmark{}, false, err
		}
		merged, err := UpdateBookmark(ctx, existing, nil, changes)

		return SavedBookmark{Bookmark: merged}, true, err
	}

	if saved, found, err := merge(); found || err != nil {
		return saved, err
	}

	settings, err := models.CurrentSettings(ctx)
	if err != nil {
		return SavedBookmark{}, err
	}
	fresh := forNewBookmark(url, changes, settings)

	created, err := db.TransactionValue(ctx, func(ctx context.Context) (models.Bookmark, error) {
		return createBookmark(ctx, url, normalized, fresh)
	})
	// A concurrent save of the same URL won the race, so merge into it...
	if db.IsUniqueViolation(err) {
		if saved, found, mergeErr := merge(); found || mergeErr != nil {
			return saved, mergeErr
		}
	}
	if err != nil {
		return SavedBookmark{}, err
	}

	return SavedBookmark{Bookmark: created, Created: true}, nil
}

// A new bookmark is unread when the settings say so and the save does not, and gets the tags of
// the auto-tagging rules its URL matches.
func forNewBookmark(url string, changes BookmarkChanges, settings models.Settings) BookmarkChanges {
	if changes.Unread == nil {
		changes.Unread = &settings.DefaultUnread
	}

	tags := []string{}
	if changes.Tags != nil {
		tags = append(tags, *changes.Tags...)
	}
	tags = append(tags, autotags.Tags(settings.AutoTagRules, url)...)
	changes.Tags = &tags

	return changes
}

// UpdateBookmark applies changes, and url when given, to bookmark.
func UpdateBookmark(ctx context.Context, bookmark models.Bookmark, url *string, changes BookmarkChanges) (models.Bookmark, error) {
	return db.TransactionValue(ctx, func(ctx context.Context) (models.Bookmark, error) {
		return applyChanges(ctx, bookmark, url, changes)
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

func createBookmark(ctx context.Context, url, normalized string, changes BookmarkChanges) (models.Bookmark, error) {
	bookmark := models.Bookmark{URL: url, URLNormalized: normalized}

	if changes.Title != nil {
		bookmark.Title = *changes.Title
	}
	if changes.Description != nil {
		bookmark.Description = *changes.Description
	}
	if changes.Notes != nil {
		bookmark.Notes = *changes.Notes
	}
	if changes.Unread != nil {
		bookmark.Unread = *changes.Unread
	}

	if changes.CreatedAt != nil {
		bookmark.CreatedAt = *changes.CreatedAt
		bookmark.UpdatedAt = *changes.CreatedAt
		if changes.UpdatedAt != nil {
			bookmark.UpdatedAt = *changes.UpdatedAt
		}
	}

	if err := model.Create(ctx, &bookmark); err != nil {
		return models.Bookmark{}, err
	}

	return withTags(ctx, bookmark, changes.Tags)
}

func applyChanges(ctx context.Context, bookmark models.Bookmark, url *string, changes BookmarkChanges) (models.Bookmark, error) {
	values := db.Values{"updated_at": date.Now(ctx)}

	if url != nil {
		normalized := urls.Normalize(*url)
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

		values["url"] = *url
		values["url_normalized"] = normalized
	}
	if changes.Title != nil {
		values["title"] = *changes.Title
	}
	if changes.Description != nil {
		values["description"] = *changes.Description
	}
	if changes.Notes != nil {
		values["notes"] = *changes.Notes
	}
	if changes.Unread != nil {
		values["unread"] = *changes.Unread
	}

	if err := model.Update(ctx, &bookmark, values); err != nil {
		return models.Bookmark{}, err
	}

	return withTags(ctx, bookmark, changes.Tags)
}

// withTags syncs the tags when given, then brings the search index up to date.
func withTags(ctx context.Context, bookmark models.Bookmark, names *[]string) (models.Bookmark, error) {
	if names != nil {
		ids := []int64{}
		for _, name := range models.NormalizeTagNames(*names...) {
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
