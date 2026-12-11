package bookmarkchecks

import (
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/http/resources"
	"app/models"
	"app/services"
	"app/services/metadata"
	"app/support/urls"
)

type checkQuery struct {
	URL string `json:"url"`
}

func (q *checkQuery) Rules() validation.Rules {
	return validation.For(q,
		rule.Field(&q.URL, rule.Required, rule.Max(urls.MaxLength), rule.URL),
	)
}

type bookmarkCheck struct {
	Bookmark         *resources.Bookmark `json:"bookmark"`
	BasicCaptureOnly bool                `json:"basic_capture_only"`
	Metadata         metadata.Metadata   `json:"metadata"`
	AutoTags         []string            `json:"auto_tags"`
}

func Show(r *web.Request) *web.Response {
	query, err := r.Query[checkQuery]()
	if err != nil {
		return web.Fail(err)
	}
	settings, err := models.CurrentSettings(r)
	if err != nil {
		return web.Fail(err)
	}

	check := bookmarkCheck{
		Metadata: metadata.Lookup(r, services.From(r).Fetcher, query.URL),
		AutoTags: settings.AutoTagsFor(query.URL),
	}

	bookmark, err := model.Query[models.Bookmark]().
		Scope(models.Detailed).
		Scope(models.SavedAs(query.URL)).
		First(r)
	switch {
	case db.IsNotFound(err):
	case err != nil:
		return web.Fail(err)
	default:
		check.Bookmark = new(resources.NewBookmark(bookmark))
		check.BasicCaptureOnly = bookmark.HasOnlyBasicCaptures()
	}

	return web.JSON(check)
}
