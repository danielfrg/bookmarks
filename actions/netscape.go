package actions

import (
	"cmp"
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
		if err != nil && !db.IsNotFound(err) {
			return Imported{}, err
		}

		values, tags := newFromEntry(entry)
		if err == nil {
			values, tags = mergedIntoBookmark(existing, entry)
		}

		saved, err := SaveBookmarkWith(ctx, entry.URL, values, tags, CaptureNothing)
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

// A new bookmark is read or unread as the file says, and keeps the file's dates: one that was
// never modified was last modified when it was added.
func newFromEntry(entry netscape.Entry) (db.Values, []string) {
	values := filled(entry)
	values["unread"] = entry.Unread
	if entry.Added != nil {
		values["created_at"] = *entry.Added
		values["updated_at"] = *cmp.Or(entry.Modified, entry.Added)
	}

	return values, entry.Tags
}

// Importing over a bookmark adds to it: tags are joined, and an empty or absent value in the
// file never erases what is stored. Its dates stay as they are.
func mergedIntoBookmark(existing models.Bookmark, entry netscape.Entry) (db.Values, []string) {
	values := filled(entry)
	if entry.Unread {
		values["unread"] = true
	}

	return values, append(existing.TagNames(), entry.Tags...)
}

// filled are the entry's texts that are not empty.
func filled(entry netscape.Entry) db.Values {
	values := db.Values{}
	for column, text := range map[string]string{
		"title":       entry.Title,
		"description": entry.Description,
		"notes":       entry.Notes,
	} {
		if text != "" {
			values[column] = text
		}
	}

	return values
}
