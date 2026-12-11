package tags

import (
	"go.laravel.com/model"
	"go.laravel.com/web"

	"app/actions"
	"app/http/requests"
	"app/http/resources"
	"app/models"
)

func Index(r *web.Request) *web.Response {
	tags, err := model.Query[models.Tag]().WithCount("bookmarks").OrderBy("name").Get(r)
	if err != nil {
		return web.Fail(err)
	}

	return web.JSON(resources.NewTags(tags))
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

	renamed, err := actions.RenameTag(r, tag, name)
	if err != nil {
		return web.Fail(err)
	}
	tag, err = model.Query[models.Tag]().WithCount("bookmarks").Find(r, renamed.ID)
	if err != nil {
		return web.Fail(err)
	}

	return web.JSON(resources.NewTag(tag))
}

func Destroy(r *web.Request) *web.Response {
	tag, err := model.FromRoute[models.Tag](r, "tag")
	if err != nil {
		return web.Fail(err)
	}

	if err := actions.DeleteTag(r, tag); err != nil {
		return web.Fail(err)
	}

	return web.NoContent()
}
