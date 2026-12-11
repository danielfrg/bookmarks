package readertexts

import (
	"time"

	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"app/models"
	"app/services/reader"
)

type pageQuery struct {
	Offset   int `json:"offset"`
	MaxChars int `json:"max_chars"`
}

// readerPage is one page of a bookmark's reader text. Offsets and lengths count characters.
type readerPage struct {
	Status      models.ReaderStatus `json:"status"`
	Error       string              `json:"error"`
	Markdown    string              `json:"markdown"`
	Offset      int                 `json:"offset"`
	TotalChars  int                 `json:"total_chars"`
	NextOffset  *int                `json:"next_offset"`
	WordCount   int64               `json:"word_count"`
	ExtractedAt *time.Time          `json:"extracted_at"`
}

func Show(r *web.Request) *web.Response {
	bookmark, err := model.FromRoute[models.Bookmark](r, "bookmark")
	if err != nil {
		return web.Fail(err)
	}
	query, err := r.Query[pageQuery]()
	if err != nil {
		return web.Fail(err)
	}
	offset := max(query.Offset, 0)

	shown := readerPage{Status: models.ReaderNone, Offset: offset}

	text, err := model.Query[models.ReaderText]().WhereEq("bookmark_id", bookmark.ID).First(r)
	switch {
	case db.IsNotFound(err):
	case err != nil:
		return web.Fail(err)
	default:
		shown.Status = text.Status
		shown.Error = text.Error
		shown.WordCount = text.WordCount
		shown.ExtractedAt = &text.ExtractedAt
	}

	page := reader.Page(text.Markdown, offset, query.MaxChars)
	if page == nil {
		return web.Invalid("offset", "The offset field is past the end of the text.")
	}
	shown.Markdown = page.Markdown
	shown.TotalChars = page.TotalChars
	shown.NextOffset = page.NextOffset

	return web.JSON(shown)
}
