package actions

import (
	"context"

	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/models"
)

// SavedSearchAttributes is the editable part of a saved search.
type SavedSearchAttributes struct {
	Name         string
	Search       string
	AnyTags      []string
	AllTags      []string
	ExcludedTags []string
	FilterUnread models.FilterUnread
}

// CreateSavedSearch creates a saved search at the end of the list.
func CreateSavedSearch(ctx context.Context, attributes SavedSearchAttributes) (models.SavedSearch, error) {
	last, err := model.Query[models.SavedSearch]().Max[*int64](ctx, "sort_order")
	if err != nil {
		return models.SavedSearch{}, err
	}

	savedSearch := models.SavedSearch{
		Name:         attributes.Name,
		Search:       attributes.Search,
		AnyTags:      tagList(attributes.AnyTags),
		AllTags:      tagList(attributes.AllTags),
		ExcludedTags: tagList(attributes.ExcludedTags),
		FilterUnread: attributes.FilterUnread,
		SortOrder:    1,
	}
	if last != nil {
		savedSearch.SortOrder = *last + 1
	}

	if err := model.Create(ctx, &savedSearch); err != nil {
		return models.SavedSearch{}, err
	}

	return savedSearch, nil
}

// UpdateSavedSearch replaces the editable fields of savedSearch; its place in the list is kept.
func UpdateSavedSearch(ctx context.Context, savedSearch models.SavedSearch, attributes SavedSearchAttributes) (models.SavedSearch, error) {
	err := model.Update(ctx, &savedSearch, db.Values{
		"name":          attributes.Name,
		"search":        attributes.Search,
		"any_tags":      tagList(attributes.AnyTags),
		"all_tags":      tagList(attributes.AllTags),
		"excluded_tags": tagList(attributes.ExcludedTags),
		"filter_unread": attributes.FilterUnread,
	})

	return savedSearch, err
}

// ReorderSavedSearches puts the listed saved searches in this order. An id that does not exist is a 404.
func ReorderSavedSearches(ctx context.Context, ids []int64) error {
	return db.Transaction(ctx, func(ctx context.Context) error {
		for position, id := range ids {
			savedSearch, err := model.Find[models.SavedSearch](ctx, id)
			if err != nil {
				return err
			}
			if err := model.Update(ctx, &savedSearch, db.Values{"sort_order": int64(position) + 1}); err != nil {
				return err
			}
		}

		return nil
	})
}

func tagList(names []string) db.JSON[[]string] {
	return db.JSON[[]string]{V: models.NormalizeTagNames(names...)}
}
