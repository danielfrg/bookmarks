// Package tags serves the tags page and its changes.
package tags

import (
	"go.laravel.com/head"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"app/actions"
	"app/http/requests"
	"app/http/resources"
	"app/models"
)

func Index(r *web.Request) *web.Response {
	head.Merge(r, head.Head{Title: "Tags"})

	tags, err := model.Query[models.Tag]().WithCount("bookmarks").OrderBy("name").Get(r)
	if err != nil {
		return web.Fail(err)
	}

	return inertia.Render("Tags/Index", inertia.Props{"tags": resources.NewTags(tags)})
}

func Update(r *web.Request) *web.Response {
	tag, err := model.FromRoute[models.Tag](r, "tag")
	if err != nil {
		return web.Fail(err)
	}
	input, err := r.Validate[requests.RenameTag]()
	if err != nil {
		return web.Fail(err)
	}
	name, err := input.SingleName()
	if err != nil {
		return web.Fail(err)
	}

	if _, err := actions.RenameTag(r, tag, name); err != nil {
		return web.Fail(err)
	}

	return web.Redirect("/tags")
}

func Destroy(r *web.Request) *web.Response {
	tag, err := model.FromRoute[models.Tag](r, "tag")
	if err != nil {
		return web.Fail(err)
	}

	if err := actions.DeleteTag(r, tag); err != nil {
		return web.Fail(err)
	}

	return web.Redirect("/tags")
}
