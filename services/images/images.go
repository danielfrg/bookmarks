// Package images keeps favicons and preview images: plain files in a directory, served as
// untrusted content.
package images

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"

	"go.laravel.com/model"
	"go.laravel.com/str"
	"go.laravel.com/web"
	"golang.org/x/net/idna"

	"app/models"
	"app/services"
	"app/services/fetch"
)

const maxImageBytes = 5 << 20

// Serve serves name from directory. Anything but a plain file name, or a missing file, is a 404.
func Serve(directory, name string) *web.Response {
	if !isPlain(name) {
		return web.Abort(http.StatusNotFound)
	}
	contents, err := os.ReadFile(filepath.Join(directory, name))
	if err != nil {
		return web.Abort(http.StatusNotFound)
	}

	return &web.Response{
		Status: http.StatusOK,
		Header: http.Header{
			"Content-Type":            {ImageType(contents)},
			"X-Content-Type-Options":  {"nosniff"},
			"Content-Security-Policy": {"default-src 'none'; style-src 'unsafe-inline'; sandbox"},
			"Cache-Control":           {"public, max-age=86400"},
		},
		Body: contents,
	}
}

func isPlain(name string) bool {
	if name == "" || strings.HasPrefix(name, ".") {
		return false
	}
	for _, c := range name {
		if !isASCIIAlphanumeric(c) && c != '.' && c != '_' && c != '-' {
			return false
		}
	}

	return true
}

func isASCIIAlphanumeric(c rune) bool {
	return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9'
}

// ImageType is the image type from the first bytes; what is not recognized is served as opaque
// bytes.
func ImageType(contents []byte) string {
	head := string(contents[:min(len(contents), 512)])
	switch {
	case strings.HasPrefix(head, "\x89PNG"):
		return "image/png"
	case strings.HasPrefix(head, "\xFF\xD8\xFF"):
		return "image/jpeg"
	case strings.HasPrefix(head, "GIF8"):
		return "image/gif"
	case strings.HasPrefix(head, "\x00\x00\x01\x00"):
		return "image/x-icon"
	case len(head) >= 12 && head[:4] == "RIFF" && head[8:12] == "WEBP":
		return "image/webp"
	case strings.Contains(strings.ToLower(head), "<svg"):
		return "image/svg+xml"
	default:
		return "application/octet-stream"
	}
}

// DownloadFavicon fetches the favicon of pageURL's site from provider (a template containing
// {url}) into directory, and returns the file's name.
func DownloadFavicon(ctx context.Context, fetcher *fetch.Fetcher, provider, pageURL, directory string) (string, error) {
	page, err := url.Parse(pageURL)
	if err != nil || !page.IsAbs() {
		return "", errors.New("the page URL is not valid")
	}
	host := strings.ToLower(page.Hostname())
	if host == "" {
		return "", errors.New("the page URL has no host")
	}
	if ascii, err := idna.Lookup.ToASCII(host); err == nil {
		host = ascii
	}
	if strings.Contains(host, ":") {
		host = "[" + host + "]"
	}
	origin := page.Scheme + "://" + host
	if port := page.Port(); port != "" && port != defaultPorts[page.Scheme] {
		origin += ":" + port
	}

	image, err := fetcher.Get(ctx, strings.ReplaceAll(provider, "{url}", formEncode(origin)), maxImageBytes)
	if err != nil {
		return "", err
	}
	if !image.IsSuccess() || image.Truncated || !strings.HasPrefix(image.MediaType(), "image/") {
		return "", errors.New("the favicon provider did not return an image")
	}

	safeHost := strings.Map(func(c rune) rune {
		if c >= 'a' && c <= 'z' || c >= '0' && c <= '9' || c == '.' || c == '-' {
			return c
		}

		return '_'
	}, host)
	name := safeHost + ".png"
	if err := write(directory, name, image.Body); err != nil {
		return "", err
	}

	return name, nil
}

var defaultPorts = map[string]string{"http": "80", "https": "443"}

// formEncode encodes value as a form field: letters, digits and *-._ stay, a space is +.
func formEncode(value string) string {
	var encoded strings.Builder
	for _, b := range []byte(value) {
		switch {
		case isASCIIAlphanumeric(rune(b)), b == '*', b == '-', b == '.', b == '_':
			encoded.WriteByte(b)
		case b == ' ':
			encoded.WriteByte('+')
		default:
			fmt.Fprintf(&encoded, "%%%02X", b)
		}
	}

	return encoded.String()
}

// DownloadPreview downloads imageURL into directory and returns the file's name, which is the
// hash of the URL.
func DownloadPreview(ctx context.Context, fetcher *fetch.Fetcher, imageURL, directory string) (string, error) {
	image, err := fetcher.Get(ctx, imageURL, maxImageBytes)
	if err != nil {
		return "", err
	}
	if !image.IsSuccess() || image.Truncated {
		return "", errors.New("the preview image could not be downloaded")
	}
	extensions := map[string]string{
		"image/jpeg":    "jpg",
		"image/png":     "png",
		"image/gif":     "gif",
		"image/svg+xml": "svg",
		"image/webp":    "webp",
	}
	extension, supported := extensions[image.MediaType()]
	if !supported {
		return "", fmt.Errorf("unsupported image type %s", image.MediaType())
	}

	hash := sha256.Sum256([]byte(imageURL))
	name := hex.EncodeToString(hash[:]) + "." + extension
	if err := write(directory, name, image.Body); err != nil {
		return "", err
	}

	return name, nil
}

// Remove deletes an image; a missing file is not an error.
func Remove(directory, name string) {
	_ = os.Remove(filepath.Join(directory, name))
}

// RemovePreviewIfUnused deletes a preview file with its last user: preview files are shared by
// bookmarks with the same image.
func RemovePreviewIfUnused(ctx context.Context, name string) error {
	stillUsed, err := model.Query[models.Bookmark]().Where("preview_file", "=", name).Exists(ctx)
	if err != nil {
		return err
	}
	if !stillUsed {
		Remove(services.From(ctx).Bookmarks.PreviewsDir(), name)
	}

	return nil
}

func write(directory, name string, contents []byte) error {
	if err := os.MkdirAll(directory, 0o755); err != nil {
		return err
	}
	// Two jobs may write the same name at once (a site's favicon), each through its own file, so
	// neither sees the other's half-written one.
	temporary := filepath.Join(directory, ".tmp-"+str.Random(8)+"-"+name)
	if err := os.WriteFile(temporary, contents, 0o644); err != nil {
		return err
	}

	return os.Rename(temporary, filepath.Join(directory, name))
}
