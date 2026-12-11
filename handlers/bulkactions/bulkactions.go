// Package bulkactions runs one action on many bookmarks of the list.
package bulkactions

import (
	"errors"
	"fmt"

	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/web"

	"app/actions"
	"app/http/requests"
	"app/services/search"
)

func Store(r *web.Request) *web.Response {
	list, err := requests.ListQueryFrom(r)
	if err != nil {
		return web.Fail(err)
	}
	input, err := r.Validate[requests.BulkSelectionInput]()
	if err != nil {
		return web.Fail(err)
	}

	action, err := input.Action.WithTags(input.Tags)
	if err != nil {
		return web.Fail(err)
	}
	selection := actions.BulkSelection{IDs: input.IDs}
	if input.AllMatching {
		matching, err := list.Search(r)
		if _, unreadable := errors.AsType[*search.InvalidQuery](err); unreadable || db.IsNotFound(err) {
			return web.Invalid("query", "The search could not be read.")
		}
		if err != nil {
			return web.Fail(err)
		}

		selection, err = requests.BulkSelection(matching, input.Action, list.HasSavedSearch())
		if err != nil {
			return web.Fail(err)
		}
	}

	affected, err := actions.RunBulkAction(r, selection, action)
	if err != nil {
		return web.Fail(err)
	}

	noun := "bookmarks"
	if affected == 1 {
		noun = "bookmark"
	}
	inertia.Flash(r, "notice", fmt.Sprintf("Updated %d %s", affected, noun))

	return list.WithoutDialog().Redirect()
}
