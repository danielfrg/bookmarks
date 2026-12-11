package bookmarks

import (
	"errors"
	"slices"

	"go.laravel.com/model"
	"go.laravel.com/web"

	"app/actions"
	"app/http/requests"
	"app/http/resources"
	"app/models"
	"app/services/search"
	"app/support/query"
)

const (
	defaultLimit = 50
	maxLimit     = 500
)

type listQuery struct {
	Q           string      `json:"q"`
	Unread      string      `json:"unread"`
	Sort        models.Sort `json:"sort"`
	SavedSearch *int64      `json:"saved_search"`
	Limit       int         `json:"limit"`
	Offset      int         `json:"offset"`
}

type bookmarkList struct {
	Count   int         `json:"count"`
	Results []searchHit `json:"results"`
}

type searchHit struct {
	resources.Bookmark
	Snippet string `json:"snippet"`
}

type saveOptions struct {
	Capture string `json:"capture"`
}

func Index(r *web.Request) *web.Response {
	list, err := r.Query[listQuery]()
	if err != nil {
		return web.Fail(err)
	}

	expr, err := search.Parse(list.Q)
	if invalid, ok := errors.AsType[*search.InvalidQuery](err); ok {
		return web.Invalid("q", invalid.Message)
	}
	if err != nil {
		return web.Fail(err)
	}

	var saved query.Expr
	if list.SavedSearch != nil {
		savedSearch, err := model.Find[models.SavedSearch](r, *list.SavedSearch)
		if err != nil {
			return web.Fail(err)
		}
		// It was valid when saved, so a rule that no longer parses is our bug...
		saved, err = savedSearch.Expr()
		if err != nil {
			return web.Fail(err)
		}
	}

	matching := search.Search{
		Expr:     query.AndAll(expr, saved),
		Sort:     models.AddedDesc,
		Snippets: list.Q != "",
	}
	switch list.Unread {
	case "yes":
		matching.Unread = new(true)
	case "no":
		matching.Unread = new(false)
	}
	if slices.Contains(models.Sorts, list.Sort) {
		matching.Sort = list.Sort
	}

	limit := defaultLimit
	if list.Limit > 0 {
		limit = min(list.Limit, maxLimit)
	}

	count, err := matching.Count(r)
	if err != nil {
		return web.Fail(err)
	}
	hits, err := matching.Hits(r, limit, max(list.Offset, 0))
	if err != nil {
		return web.Fail(err)
	}

	results := make([]searchHit, 0, len(hits))
	for _, hit := range hits {
		results = append(results, searchHit{Bookmark: resources.NewBookmark(hit.Bookmark), Snippet: hit.Snippet})
	}

	return web.JSON(bookmarkList{Count: count, Results: results})
}

func Store(r *web.Request) *web.Response {
	options, err := r.Query[saveOptions]()
	if err != nil {
		return web.Fail(err)
	}
	input, err := r.Validate[requests.NewBookmark]()
	if err != nil {
		return web.Fail(err)
	}

	capture := actions.CaptureByServer
	if options.Capture == "none" {
		capture = actions.CaptureNothing
	}

	saved, err := actions.SaveBookmarkWith(r, input.URL, input.Changes(), capture)
	if err != nil {
		return web.Fail(err)
	}

	if saved.Created {
		return web.Created(resources.NewBookmark(saved.Bookmark))
	}

	return web.JSON(resources.NewBookmark(saved.Bookmark))
}

func Show(r *web.Request) *web.Response {
	bookmark, err := model.Query[models.Bookmark]().Scope(models.Detailed).FromRoute(r, "bookmark")
	if err != nil {
		return web.Fail(err)
	}

	return web.JSON(resources.NewBookmark(bookmark))
}

func Update(r *web.Request) *web.Response {
	bookmark, err := model.FromRoute[models.Bookmark](r, "bookmark")
	if err != nil {
		return web.Fail(err)
	}

	input, err := r.Validate[requests.EditBookmark]()
	if err != nil {
		return web.Fail(err)
	}

	bookmark, err = actions.UpdateBookmark(r, bookmark, input.NewURL(), input.Changes())
	if err != nil {
		return web.Fail(err)
	}

	return web.JSON(resources.NewBookmark(bookmark))
}

func Destroy(r *web.Request) *web.Response {
	bookmark, err := model.FromRoute[models.Bookmark](r, "bookmark")
	if err != nil {
		return web.Fail(err)
	}

	if err := actions.DeleteBookmark(r, bookmark); err != nil {
		return web.Fail(err)
	}

	return web.NoContent()
}
