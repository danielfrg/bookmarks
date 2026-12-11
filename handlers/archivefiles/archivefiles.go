package archivefiles

import (
	"net/http"

	"go.laravel.com/model"
	"go.laravel.com/web"

	"app/models"
	files "app/services/archivefiles"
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

	return Contents(r, archive).WithHeader("Content-Security-Policy", policy)
}

// Contents is the archive's decompressed contents with its type; 404 when the file is gone.
func Contents(r *web.Request, archive models.Archive) *web.Response {
	contents, found, err := files.Read(r, archive.FileName)
	if err != nil {
		return web.Fail(err)
	}
	if !found {
		return web.Abort(http.StatusNotFound)
	}

	contentType := archive.ContentType
	if contentType == "text/html" {
		contentType = "text/html; charset=utf-8"
	}

	return &web.Response{
		Status: http.StatusOK,
		Header: http.Header{
			"Content-Type":           {contentType},
			"X-Content-Type-Options": {"nosniff"},
			"Cache-Control":          {"private, max-age=3600"},
		},
		Body: contents,
	}
}
