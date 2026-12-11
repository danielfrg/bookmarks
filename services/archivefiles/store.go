package archivefiles

import (
	"context"
	"fmt"
	"net/http"
	"strings"

	"go.laravel.com/date"
	"go.laravel.com/model"
	"go.laravel.com/str"
	"go.laravel.com/web"

	"app/models"
	"app/services"
)

// NewArchive is a new archive file.
type NewArchive struct {
	Source models.Source
	// As the client named it; reduced to its media type when stored.
	ContentType string
	DisplayName string
	Contents    []byte
}

// TooLargeError is an archive over the upload limit.
type TooLargeError struct {
	LimitMB int
}

func (e *TooLargeError) Error() string {
	return fmt.Sprintf("The archive exceeds the upload limit of %d MB.", e.LimitMB)
}

func (e *TooLargeError) StatusCode() int {
	return http.StatusRequestEntityTooLarge
}

// Store writes the file gzipped on disk and records it as an archive of the bookmark.
func Store(ctx context.Context, bookmark *models.Bookmark, archive NewArchive) (models.Archive, error) {
	limits := services.From(ctx).Bookmarks
	if int64(len(archive.Contents)) > limits.MaxUploadBytes() {
		return models.Archive{}, &TooLargeError{LimitMB: limits.MaxUploadMB}
	}

	now := date.Now(ctx)
	fileName := fmt.Sprintf("%d/%d-%s-%s.gz", bookmark.ID, now.UnixMilli(), archive.Source, strings.ToLower(str.Random(6)))
	if err := Write(ctx, fileName, archive.Contents); err != nil {
		return models.Archive{}, err
	}

	stored := models.Archive{
		BookmarkID:  bookmark.ID,
		Source:      archive.Source,
		ContentType: mediaType(archive.ContentType),
		FileName:    fileName,
		DisplayName: archive.DisplayName,
		FileSize:    int64(len(archive.Contents)),
		CreatedAt:   now,
	}
	if err := model.Create(ctx, &stored); err != nil {
		// A file without a row would never be cleaned up...
		if removeErr := Remove(ctx, fileName); removeErr != nil {
			return models.Archive{}, removeErr
		}

		return models.Archive{}, err
	}

	return stored, nil
}

// Serve answers with the archive's decompressed contents and its type; 404 when the file is gone.
func Serve(ctx context.Context, archive models.Archive) *web.Response {
	contents, found, err := Read(ctx, archive.FileName)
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

// mediaType reduces a Content-Type to its lower-case media type ("text/html; charset=utf-8" is "text/html").
func mediaType(contentType string) string {
	media, _, _ := strings.Cut(contentType, ";")
	media = strings.ToLower(strings.TrimSpace(media))
	if media == "" {
		return "application/octet-stream"
	}

	return media
}
