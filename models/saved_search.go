package models

import (
	"time"

	"go.laravel.com/db"

	"app/support/query"
)

type FilterUnread string

const (
	FilterUnreadOff FilterUnread = "off"
	FilterUnreadYes FilterUnread = "yes"
	FilterUnreadNo  FilterUnread = "no"
)

// SavedSearch is a search with tag rules, saved under a name.
type SavedSearch struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
	// The search text, in the query language.
	Search       string            `json:"search"`
	AnyTags      db.JSON[[]string] `json:"any_tags"`
	AllTags      db.JSON[[]string] `json:"all_tags"`
	ExcludedTags db.JSON[[]string] `json:"excluded_tags"`
	FilterUnread FilterUnread      `json:"filter_unread" db:",default"`
	SortOrder    int64             `json:"sort_order"`
	CreatedAt    time.Time         `json:"created_at"`
	UpdatedAt    time.Time         `json:"updated_at"`
}

// Expr is its search AND (any of AnyTags) AND each of AllTags AND NOT each of ExcludedTags AND
// its unread filter. Nil when it has no rules at all.
func (s *SavedSearch) Expr() (query.Expr, error) {
	search, err := query.Parse(s.Search)
	if err != nil {
		return nil, err
	}

	var any query.Expr
	for _, name := range s.AnyTags.V {
		if any == nil {
			any = query.Tag{Name: name}
		} else {
			any = query.Or{Left: any, Right: query.Tag{Name: name}}
		}
	}

	parts := []query.Expr{search, any}
	for _, name := range s.AllTags.V {
		parts = append(parts, query.Tag{Name: name})
	}
	for _, name := range s.ExcludedTags.V {
		parts = append(parts, query.Not{Inner: query.Tag{Name: name}})
	}

	unread := query.Keyword{Name: "unread"}
	switch s.FilterUnread {
	case FilterUnreadYes:
		parts = append(parts, unread)
	case FilterUnreadNo:
		parts = append(parts, query.Not{Inner: unread})
	}

	return query.AndAll(parts...), nil
}
