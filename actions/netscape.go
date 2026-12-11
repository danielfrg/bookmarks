package actions

import (
	"context"

	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/models"
	"app/services/netscape"
	"app/support/urls"
)

// Imported is what an import did with the entries of its file.
type Imported struct {
	Created int `json:"created"`
	Updated int `json:"updated"`
	// Entries whose URL is not one a bookmark can have.
	Skipped int `json:"skipped"`
}

// ImportNetscape saves every entry of a Netscape file, without capturing the pages.
func ImportNetscape(ctx context.Context, html string) (Imported, error) {
	var imported Imported

	for _, entry := range netscape.Parse(html) {
		if !urls.IsValid(entry.URL) {
			imported.Skipped++
			continue
		}

		existing, err := model.Query[models.Bookmark]().
			With("tags").
			WhereEq("url_normalized", urls.Normalize(entry.URL)).
			First(ctx)

		var changes BookmarkChanges
		switch {
		case db.IsNotFound(err):
			changes = newFromEntry(entry)
		case err != nil:
			return Imported{}, err
		default:
			changes = mergedIntoBookmark(existing, entry)
		}

		saved, err := SaveBookmarkWith(ctx, entry.URL, changes, CaptureNothing)
		if err != nil {
			return Imported{}, err
		}
		if saved.Created {
			imported.Created++
		} else {
			imported.Updated++
		}
	}

	return imported, nil
}

// ExportNetscape renders every bookmark as a Netscape file, oldest first.
func ExportNetscape(ctx context.Context) (string, error) {
	bookmarks, err := model.Query[models.Bookmark]().
		With("tags").
		OrderBy("created_at").
		OrderBy("id").
		Get(ctx)
	if err != nil {
		return "", err
	}

	return netscape.Render(bookmarks), nil
}

func newFromEntry(entry netscape.Entry) BookmarkChanges {
	return BookmarkChanges{
		Title:       notEmpty(entry.Title),
		Description: &entry.Description,
		Notes:       notEmpty(entry.Notes),
		Tags:        &entry.Tags,
		Unread:      &entry.Unread,
		CreatedAt:   entry.Added,
		UpdatedAt:   entry.Modified,
	}
}

// Importing over a bookmark adds to it: tags are joined, and an empty or absent value in the
// file never erases what is stored. Its dates stay as they are.
func mergedIntoBookmark(existing models.Bookmark, entry netscape.Entry) BookmarkChanges {
	tags := append(existing.TagNames(), entry.Tags...)

	changes := BookmarkChanges{
		Title:       notEmpty(entry.Title),
		Description: notEmpty(entry.Description),
		Notes:       notEmpty(entry.Notes),
		Tags:        &tags,
	}
	if entry.Unread {
		changes.Unread = &entry.Unread
	}

	return changes
}

func notEmpty(text string) *string {
	if text == "" {
		return nil
	}

	return &text
}
