package models

import (
	"cmp"
	"slices"
	"time"

	"go.laravel.com/model"

	"app/support/urls"
)

type Bookmark struct {
	ID            int64        `json:"id"`
	URL           string       `json:"url" db:"url"`
	URLNormalized string       `json:"url_normalized" db:"url_normalized"`
	Title         string       `json:"title"`
	Description   string       `json:"description"`
	Notes         string       `json:"notes"`
	Unread        bool         `json:"unread"`
	FaviconFile   *string      `json:"favicon_file"`
	PreviewFile   *string      `json:"preview_file"`
	WebArchiveURL *string      `json:"web_archive_url" db:"web_archive_url"`
	ReaderStatus  ReaderStatus `json:"reader_status" db:",default"`
	CreatedAt     time.Time    `json:"created_at"`
	UpdatedAt     time.Time    `json:"updated_at"`

	Tags       []Tag       `json:"tags,omitzero" model:"belongs_to_many"`
	Archives   []Archive   `json:"archives,omitzero" model:"has_many"`
	ReaderText *ReaderText `json:"reader_text,omitzero" model:"has_one"`
}

type Sort string

const (
	AddedDesc    Sort = "added_desc"
	AddedAsc     Sort = "added_asc"
	ModifiedDesc Sort = "modified_desc"
	ModifiedAsc  Sort = "modified_asc"
	TitleAsc     Sort = "title_asc"
	TitleDesc    Sort = "title_desc"
	// Best match first; the search service orders by rank, and the rest falls back to newest first.
	Relevance Sort = "relevance"
)

var Sorts = []Sort{AddedDesc, AddedAsc, ModifiedDesc, ModifiedAsc, TitleAsc, TitleDesc, Relevance}

// Detailed loads what a bookmark is shown with: its tags and its archives, newest first.
func Detailed(q *model.Builder[Bookmark]) *model.Builder[Bookmark] {
	return q.With("tags").WithQuery("archives", NewestFirst)
}

// SavedAs is the bookmark of url, however the URL is written.
func SavedAs(url string) func(*model.Builder[Bookmark]) *model.Builder[Bookmark] {
	return func(q *model.Builder[Bookmark]) *model.Builder[Bookmark] {
		return q.WhereEq("url_normalized", urls.Normalize(url))
	}
}

// Sorted orders a list of bookmarks, with the id as a tie-breaker so pages are stable.
func Sorted(sort Sort) func(*model.Builder[Bookmark]) *model.Builder[Bookmark] {
	return func(q *model.Builder[Bookmark]) *model.Builder[Bookmark] {
		switch sort {
		case AddedAsc:
			return q.OrderBy("created_at").OrderBy("id")
		case ModifiedDesc:
			return q.OrderByDesc("updated_at").OrderByDesc("id")
		case ModifiedAsc:
			return q.OrderBy("updated_at").OrderBy("id")
		case TitleAsc:
			return q.OrderByRaw("lower(title)").OrderBy("id")
		case TitleDesc:
			return q.OrderByRaw("lower(title) desc").OrderByDesc("id")
		default:
			return q.OrderByDesc("created_at").OrderByDesc("id")
		}
	}
}

// LatestArchive is the newest archive, as the details list them. Needs Archives loaded.
func (b *Bookmark) LatestArchive() *Archive {
	return latest(b.Archives)
}

// LatestReadableArchive is the newest archive reader text can be extracted from. Needs Archives loaded.
func (b *Bookmark) LatestReadableArchive() *Archive {
	readable := slices.DeleteFunc(slices.Clone(b.Archives), func(archive Archive) bool {
		return !archive.IsReadable()
	})

	return latest(readable)
}

// HasOnlyBasicCaptures reports at least one archive, and every one a basic server capture. Needs Archives loaded.
func (b *Bookmark) HasOnlyBasicCaptures() bool {
	if len(b.Archives) == 0 {
		return false
	}

	return !slices.ContainsFunc(b.Archives, func(archive Archive) bool {
		return archive.Source != SourceServer
	})
}

// TagNames are the names of the loaded tags, sorted.
func (b *Bookmark) TagNames() []string {
	names := make([]string, 0, len(b.Tags))
	for _, tag := range b.Tags {
		names = append(names, tag.Name)
	}
	slices.Sort(names)

	return names
}

func latest(archives []Archive) *Archive {
	if len(archives) == 0 {
		return nil
	}

	newest := slices.MaxFunc(archives, func(a, b Archive) int {
		return cmp.Or(a.CreatedAt.Compare(b.CreatedAt), cmp.Compare(a.ID, b.ID))
	})

	return &newest
}
