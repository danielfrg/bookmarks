package feature_test

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"go.laravel.com/httpclienttest"
	"go.laravel.com/model"

	"app/models"
	"app/services"
	"app/services/images"
	"app/tests"
)

func writeImage(t *testing.T, directory, name string, contents []byte) {
	t.Helper()
	if err := os.MkdirAll(directory, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(directory, name), contents, 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestImagesAreServedAsUntrustedContent(t *testing.T) {
	client := tests.New(t)
	settings := services.From(client.Context()).Bookmarks
	writeImage(t, settings.FaviconsDir(), "example.com.png", []byte("\x89PNG\x01\x02\x03"))
	writeImage(t, settings.PreviewsDir(), "abc123.jpg", []byte("\xFF\xD8\xFF\xE0\x01"))
	writeImage(t, settings.FaviconsDir(), "vector.svg", []byte(`<?xml version="1.0"?><svg xmlns="http://www.w3.org/2000/svg"/>`))

	favicon := images.Serve(settings.FaviconsDir(), "example.com.png")
	if favicon.Status != 200 || !bytes.Equal(favicon.Body, []byte("\x89PNG\x01\x02\x03")) {
		t.Errorf("got %d: %q", favicon.Status, favicon.Body)
	}
	for name, want := range map[string]string{
		"Content-Type":            "image/png",
		"X-Content-Type-Options":  "nosniff",
		"Content-Security-Policy": "default-src 'none'; style-src 'unsafe-inline'; sandbox",
		"Cache-Control":           "public, max-age=86400",
		"Set-Cookie":              "",
	} {
		if got := favicon.Header.Get(name); got != want {
			t.Errorf("%s is %q, want %q", name, got, want)
		}
	}

	if got := images.Serve(settings.PreviewsDir(), "abc123.jpg").Header.Get("Content-Type"); got != "image/jpeg" {
		t.Errorf("the preview is %s", got)
	}
	if got := images.Serve(settings.FaviconsDir(), "vector.svg").Header.Get("Content-Type"); got != "image/svg+xml" {
		t.Errorf("the vector is %s", got)
	}
}

func TestOnlyPlainFileNamesAreServed(t *testing.T) {
	client := tests.New(t)
	settings := services.From(client.Context()).Bookmarks
	writeImage(t, settings.FaviconsDir(), "ok.png", []byte("\x89PNG"))
	writeImage(t, settings.FaviconsDir(), ".hidden", []byte("secret"))
	writeImage(t, filepath.Join(settings.FaviconsDir(), "a"), "b.png", []byte("\x89PNG"))

	if served := images.Serve(settings.FaviconsDir(), "ok.png"); served.Status != 200 {
		t.Errorf("ok.png is %d", served.Status)
	}
	for _, name := range []string{
		"missing.png",
		".hidden",
		"../previews/x",
		"../favicons/ok.png",
		"a/b.png",
		"ok.png\x00.txt",
		"ok.png ",
		"",
	} {
		if served := images.Serve(settings.FaviconsDir(), name); served.Status != 404 {
			t.Errorf("%q is %d", name, served.Status)
		}
	}
	if served := images.Serve(settings.PreviewsDir(), "ok.png"); served.Status != 404 {
		t.Errorf("a favicon is served as a preview: %d", served.Status)
	}
}

func TestAFaviconIsDownloadedFromTheProviderForTheSite(t *testing.T) {
	client := tests.New(t)
	http := httpclienttest.New(client).
		Respond("icons.example.net/*blog.example.com*", httpclienttest.Text("\x89PNG").WithHeader("Content-Type", "image/png")).
		Respond("icons.example.net/*", httpclienttest.Text("<html>").WithHeader("Content-Type", "text/html"))
	app := services.From(client.Context())
	provider := "https://icons.example.net/icon?url={url}&size=32"
	directory := app.Bookmarks.FaviconsDir()

	name, err := images.DownloadFavicon(client.Context(), app.Fetcher, provider, "https://Blog.Example.com:8443/a/post?x=1", directory)
	if err != nil {
		t.Fatal(err)
	}

	if name != "blog.example.com.png" {
		t.Errorf("the file is %s", name)
	}
	if contents, _ := os.ReadFile(filepath.Join(directory, name)); string(contents) != "\x89PNG" {
		t.Errorf("the file holds %q", contents)
	}
	http.AssertSent(func(req *httpclienttest.Request) bool {
		return req.URL == "https://icons.example.net/icon?url=https%3A%2F%2Fblog.example.com%3A8443&size=32"
	})
	if entries, _ := os.ReadDir(directory); len(entries) != 1 {
		t.Errorf("temporary files are left: %v", entries)
	}

	if _, err := images.DownloadFavicon(client.Context(), app.Fetcher, provider, "https://other.example.com/", directory); err == nil {
		t.Error("a page was kept as a favicon")
	}
	http.AssertSent(func(req *httpclienttest.Request) bool {
		return strings.HasSuffix(req.URL, "?url=https%3A%2F%2Fother.example.com&size=32")
	})
}

func TestAPreviewIsNamedAfterItsURL(t *testing.T) {
	client := tests.New(t)
	httpclienttest.New(client).
		Respond("example.com/cover.jpg", httpclienttest.Text("\xFF\xD8\xFF").WithHeader("Content-Type", "image/jpeg; q=1")).
		Respond("example.com/cover.bmp", httpclienttest.Text("BM").WithHeader("Content-Type", "image/bmp")).
		Respond("example.com/gone.png", httpclienttest.Status(404))
	app := services.From(client.Context())
	directory := app.Bookmarks.PreviewsDir()

	name, err := images.DownloadPreview(client.Context(), app.Fetcher, "https://example.com/cover.jpg", directory)
	if err != nil {
		t.Fatal(err)
	}
	// The SHA-256 of the URL.
	if name != "f8ebf6e202ed59a990ae625477c0e2d9b29ae08b275dea388f16f0e562261a2f.jpg" {
		t.Errorf("the file is %s", name)
	}
	if contents, _ := os.ReadFile(filepath.Join(directory, name)); string(contents) != "\xFF\xD8\xFF" {
		t.Errorf("the file holds %q", contents)
	}

	if _, err := images.DownloadPreview(client.Context(), app.Fetcher, "https://example.com/cover.bmp", directory); err == nil || err.Error() != "unsupported image type image/bmp" {
		t.Errorf("got %v", err)
	}
	if _, err := images.DownloadPreview(client.Context(), app.Fetcher, "https://example.com/gone.png", directory); err == nil {
		t.Error("a missing image was kept")
	}
}

func TestAPreviewIsRemovedWithItsLastBookmark(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	directory := services.From(ctx).Bookmarks.PreviewsDir()
	writeImage(t, directory, "shared.png", []byte("\x89PNG"))
	writeImage(t, directory, "unused.png", []byte("\x89PNG"))
	shared := "shared.png"
	bookmark := models.Bookmark{URL: "https://example.com/", URLNormalized: "https://example.com/", PreviewFile: &shared}
	if err := model.Create(ctx, &bookmark); err != nil {
		t.Fatal(err)
	}

	for _, name := range []string{"shared.png", "unused.png", "missing.png"} {
		if err := images.RemovePreviewIfUnused(ctx, name); err != nil {
			t.Fatal(err)
		}
	}

	if _, err := os.Stat(filepath.Join(directory, "shared.png")); err != nil {
		t.Errorf("a preview in use was removed: %v", err)
	}
	if _, err := os.Stat(filepath.Join(directory, "unused.png")); !os.IsNotExist(err) {
		t.Errorf("an unused preview was kept: %v", err)
	}
}
