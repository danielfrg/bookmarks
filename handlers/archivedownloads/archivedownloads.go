package archivedownloads

import (
	"fmt"

	"go.laravel.com/model"
	"go.laravel.com/web"

	"app/handlers/archivefiles"
	"app/models"
)

func Show(r *web.Request) *web.Response {
	archive, err := model.FromRoute[models.Archive](r, "archive")
	if err != nil {
		return web.Fail(err)
	}

	extension := "bin"
	switch archive.ContentType {
	case "text/html", "application/xhtml+xml":
		extension = "html"
	case "application/pdf":
		extension = "pdf"
	}
	disposition := fmt.Sprintf(`attachment; filename="bookmark-%d-%d.%s"`, archive.BookmarkID, archive.ID, extension)

	return archivefiles.Contents(r, archive).
		WithHeader("Content-Disposition", disposition).
		WithHeader("Content-Security-Policy", "default-src 'none'; sandbox")
}
