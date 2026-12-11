package bookmarks

import (
	"context"
	"errors"
	"net/url"
	"strconv"
	"strings"

	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/models"
	"app/services/search"
	"app/support/query"
)

type Filter string

const (
	FilterAll    Filter = "all"
	FilterUnread Filter = "unread"
)

// ListQuery is the list's state, all of it in the query string: what to show, and which dialog
// is open over it.
type ListQuery struct {
	Q      string      `json:"q"`
	Filter Filter      `json:"filter"`
	Sort   models.Sort `json:"sort"`
	Page   int         `json:"page"`
	Saved  *int64      `json:"saved"`
	View   *int64      `json:"view"`
	Edit   *int64      `json:"edit"`
	Read   *int64      `json:"read"`
	New    *string     `json:"new"`
	URL    *string     `json:"url"`
	Title  *string     `json:"title"`
}

func (q *ListQuery) Rules() validation.Rules {
	return validation.For(q,
		rule.Field(&q.Filter, rule.In(FilterAll, FilterUnread)),
		rule.Field(&q.Sort, rule.In(models.Sorts...)),
		rule.Field(&q.Page, rule.Min(1)),
	)
}

// ErrSavedSearchGone means a list URL names a saved search that no longer exists.
var ErrSavedSearchGone = errors.New("the saved search no longer exists")

// ListQueryFrom reads the list's state from the request's URL. A parameter that cannot be read
// keeps its default.
func ListQueryFrom(r *web.Request) (ListQuery, error) {
	list := ListQuery{Filter: FilterAll, Sort: models.AddedDesc, Page: 1}
	err := r.QueryInto(&list)

	return list, err
}

// Search is the search this state asks for: its text, its saved search and its unread filter.
// It fails with ErrSavedSearchGone, or with a *search.InvalidQuery when the text cannot be read.
func (q ListQuery) Search(ctx context.Context) (search.Search, error) {
	var saved query.Expr
	if q.Saved != nil {
		savedSearch, err := model.Find[models.SavedSearch](ctx, *q.Saved)
		if db.IsNotFound(err) {
			return search.Search{}, ErrSavedSearchGone
		}
		if err != nil {
			return search.Search{}, err
		}

		// It was valid when saved, so a rule that no longer parses is our bug.
		if saved, err = savedSearch.Expr(); err != nil {
			return search.Search{}, err
		}
	}

	expr, err := search.Parse(q.Q)
	if err != nil {
		return search.Search{}, err
	}

	matching := search.Search{Expr: query.AndAll(expr, saved), Sort: q.Sort}
	if q.Filter == FilterUnread {
		matching.Unread = new(true)
	}

	return matching, nil
}

func (q ListQuery) HasSavedSearch() bool {
	return q.Saved != nil
}

func (q ListQuery) WithoutDialog() ListQuery {
	q.View, q.Edit, q.Read = nil, nil, nil
	q.New, q.URL, q.Title = nil, nil, nil

	return q
}

func (q ListQuery) Redirect() *web.Response {
	return web.Redirect("/" + q.queryString())
}

func (q ListQuery) isAdding() bool {
	return q.New != nil || q.URL != nil
}

func (q ListQuery) filters() filters {
	return filters{Q: q.Q, Filter: q.Filter, Sort: q.Sort, Page: q.Page, Saved: q.Saved}
}

// The query string for this state ("?..." or ""), defaults omitted.
func (q ListQuery) queryString() string {
	var pairs []string
	add := func(name, value string) {
		pairs = append(pairs, name+"="+url.QueryEscape(value))
	}
	addID := func(name string, id *int64) {
		if id != nil {
			add(name, strconv.FormatInt(*id, 10))
		}
	}

	if q.Q != "" {
		add("q", q.Q)
	}
	if q.Filter != FilterAll {
		add("filter", string(FilterUnread))
	}
	if q.Sort != models.AddedDesc {
		add("sort", string(q.Sort))
	}
	addID("saved", q.Saved)
	if q.Page > 1 {
		add("page", strconv.Itoa(q.Page))
	}
	addID("view", q.View)
	addID("edit", q.Edit)
	addID("read", q.Read)
	if q.isAdding() {
		add("new", "1")
	}
	if q.URL != nil {
		add("url", *q.URL)
	}
	if q.Title != nil {
		add("title", *q.Title)
	}

	if len(pairs) == 0 {
		return ""
	}

	return "?" + strings.Join(pairs, "&")
}

type filters struct {
	Q      string      `json:"q"`
	Filter Filter      `json:"filter"`
	Sort   models.Sort `json:"sort"`
	Page   int         `json:"page"`
	Saved  *int64      `json:"saved"`
}
