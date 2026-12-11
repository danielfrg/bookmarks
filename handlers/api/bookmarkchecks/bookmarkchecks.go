package bookmarkchecks

import (
	"context"
	"time"

	"go.laravel.com/cache"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/http/resources"
	"app/models"
	"app/services"
	"app/services/metadata"
	"app/support/autotags"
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

	check := bookmarkCheck{Metadata: PageMetadata(r, query.URL)}

	bookmark, err := model.Query[models.Bookmark]().
		Scope(models.Detailed).
		WhereEq("url_normalized", urls.Normalize(query.URL)).
		First(r)
	switch {
	case db.IsNotFound(err):
	case err != nil:
		return web.Fail(err)
	default:
		check.Bookmark = new(resources.NewBookmark(bookmark))
		check.BasicCaptureOnly = bookmark.HasOnlyBasicCaptures()
	}

	check.AutoTags, err = TagsFor(r, query.URL)
	if err != nil {
		return web.Fail(err)
	}

	return web.JSON(check)
}

// TagsFor is the tags the auto-tagging rules would add to a new bookmark of url.
func TagsFor(ctx context.Context, url string) ([]string, error) {
	settings, err := models.CurrentSettings(ctx)
	if err != nil {
		return nil, err
	}

	return models.NormalizeTagNames(autotags.Tags(settings.AutoTagRules, url)...), nil
}

// PageMetadata is the page's metadata, remembered for a while: the add form asks again as the
// URL is typed. A page that cannot be fetched has none.
func PageMetadata(ctx context.Context, url string) metadata.Metadata {
	key := "page-metadata:" + url
	if cached, found, err := cache.Get[metadata.Metadata](ctx, key); err == nil && found {
		return cached
	}

	found, err := metadata.Fetch(ctx, services.From(ctx).Fetcher, url)
	if err != nil {
		return metadata.Metadata{}
	}
	_ = cache.Put(ctx, key, found, 10*time.Minute)

	return found
}
