package archivefiles

import (
	"go.laravel.com/model"
	"go.laravel.com/web"

	"app/models"
	"app/services/archivefiles"
)

// Show serves an archive inline, in a sandbox: the saved page must not act as this site.
func Show(r *web.Request) *web.Response {
	archive, err := model.FromRoute[models.Archive](r, "archive")
	if err != nil {
		return web.Fail(err)
	}

	policy := "default-src 'none'; sandbox"
	switch archive.ContentType {
	case "text/html", "application/xhtml+xml":
		policy = "sandbox allow-scripts"
	case "application/pdf":
		policy = "default-src 'none'; object-src 'self'"
	}

	return archivefiles.Serve(r, archive).WithHeader("Content-Security-Policy", policy)
}
