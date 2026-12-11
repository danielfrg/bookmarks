package feature_test

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"go.laravel.com/laraveltest"

	"app/actions"
	"app/database/factories"
	"app/models"
	"app/services"
	"app/services/archivefiles"
	"app/tests"
)

func servedFile(t *testing.T, directory, name string, contents []byte) {
	t.Helper()

	if err := os.MkdirAll(directory, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(directory, name), contents, 0o644); err != nil {
		t.Fatal(err)
	}
}

func servedArchive(t *testing.T, client *laraveltest.Client, contentType string, contents []byte) models.Archive {
	t.Helper()

	bookmark := client.Create(factories.Bookmark)
	archive, err := actions.AddArchive(client.Context(), &bookmark, archivefiles.NewArchive{
		Source:      models.SourceExtension,
		ContentType: contentType,
		DisplayName: "page",
		Contents:    contents,
	})
	if err != nil {
		t.Fatal(err)
	}

	return archive
}

func TestFaviconsAndPreviewsAreServedAsUntrustedImages(t *testing.T) {
	client := tests.New(t)
	settings := services.From(client.Context()).Bookmarks
	servedFile(t, settings.FaviconsDir(), "example.com.png", []byte("\x89PNG\x01\x02\x03"))
	servedFile(t, settings.PreviewsDir(), "abc123.jpg", []byte("\xFF\xD8\xFF\xE0\x01"))
	servedFile(t, settings.FaviconsDir(), "vector.svg", []byte(`<?xml version="1.0"?><svg xmlns="http://www.w3.org/2000/svg"/>`))

	client.Get("/favicons/example.com.png").
		AssertOK().
		AssertHeader("Content-Type", "image/png").
		AssertHeader("X-Content-Type-Options", "nosniff").
		AssertHeader("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'; sandbox").
		AssertHeader("Cache-Control", "public, max-age=86400").
		AssertHeaderMissing("Set-Cookie")
	client.Get("/previews/abc123.jpg").AssertOK().AssertHeader("Content-Type", "image/jpeg")
	client.Get("/favicons/vector.svg").AssertOK().AssertHeader("Content-Type", "image/svg+xml")
}

func TestOnlyPlainFileNamesAreServedOverHTTP(t *testing.T) {
	client := tests.New(t)
	settings := services.From(client.Context()).Bookmarks
	servedFile(t, settings.FaviconsDir(), "ok.png", []byte("\x89PNG"))
	servedFile(t, settings.FaviconsDir(), ".hidden", []byte("secret"))

	client.Get("/favicons/ok.png").AssertOK()
	for _, path := range []string{
		"/favicons/missing.png",
		"/favicons/.hidden",
		"/favicons/..%2Fpreviews%2Fx",
		"/favicons/a%2Fb.png",
		"/previews/ok.png",
		"/favicons/ok.png%00.txt",
	} {
		client.Get(path).AssertNotFound()
	}
}

func TestAnArchiveIsServedInASandbox(t *testing.T) {
	client := tests.New(t)
	archive := servedArchive(t, client, "text/html", []byte("<html><body>Hello archive</body></html>"))

	client.Get(fmt.Sprintf("/archives/%d", archive.ID)).
		AssertOK().
		AssertSee("Hello archive").
		AssertHeader("Content-Type", "text/html; charset=utf-8").
		AssertHeader("Content-Security-Policy", "sandbox allow-scripts").
		AssertHeader("X-Content-Type-Options", "nosniff").
		AssertHeader("Cache-Control", "private, max-age=3600").
		AssertHeaderMissing("Content-Encoding").
		AssertHeaderMissing("Content-Disposition").
		AssertHeaderMissing("Set-Cookie")
}

func TestAnArchiveIsDownloadedUnderANameOfItsOwn(t *testing.T) {
	client := tests.New(t)
	archive := servedArchive(t, client, "text/html", []byte("<html><body>Hello archive</body></html>"))

	client.Get(fmt.Sprintf("/archives/%d/download", archive.ID)).
		AssertOK().
		AssertSee("Hello archive").
		AssertHeader("Content-Type", "text/html; charset=utf-8").
		AssertHeader(
			"Content-Disposition",
			fmt.Sprintf(`attachment; filename="bookmark-%d-%d.html"`, archive.BookmarkID, archive.ID),
		).
		AssertHeader("Content-Security-Policy", "default-src 'none'; sandbox").
		AssertHeader("X-Content-Type-Options", "nosniff").
		AssertHeader("Cache-Control", "private, max-age=3600").
		AssertHeaderMissing("Set-Cookie")
}

func TestTheSandboxAndTheFileNameDependOnTheArchiveType(t *testing.T) {
	client := tests.New(t)

	for _, c := range []struct{ contentType, policy, extension string }{
		{"application/xhtml+xml", "sandbox allow-scripts", "html"},
		{"application/pdf", "default-src 'none'; object-src 'self'", "pdf"},
		{"image/png", "default-src 'none'; sandbox", "bin"},
	} {
		archive := servedArchive(t, client, c.contentType, []byte("contents"))

		client.Get(fmt.Sprintf("/archives/%d", archive.ID)).
			AssertOK().
			AssertHeader("Content-Type", c.contentType).
			AssertHeader("Content-Security-Policy", c.policy)
		client.Get(fmt.Sprintf("/archives/%d/download", archive.ID)).
			AssertOK().
			AssertHeader(
				"Content-Disposition",
				fmt.Sprintf(`attachment; filename="bookmark-%d-%d.%s"`, archive.BookmarkID, archive.ID, c.extension),
			).
			AssertHeader("Content-Security-Policy", "default-src 'none'; sandbox")
	}
}

func TestAnArchiveWithoutItsFileIsNotFound(t *testing.T) {
	client := tests.New(t)
	archive := servedArchive(t, client, "text/html", []byte("<html></html>"))
	file := filepath.Join(services.From(client.Context()).Bookmarks.ArchivesDir(), archive.FileName)
	if err := os.Remove(file); err != nil {
		t.Fatal(err)
	}

	client.Get(fmt.Sprintf("/archives/%d", archive.ID)).AssertNotFound()
	client.Get(fmt.Sprintf("/archives/%d/download", archive.ID)).AssertNotFound()
	client.Get(fmt.Sprintf("/archives/%d", archive.ID+999)).AssertNotFound()
	client.Get("/archives/abc").AssertNotFound()
	client.Get("/archives/abc/download").AssertNotFound()
}
