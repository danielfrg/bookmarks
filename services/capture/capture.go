// Package capture makes a basic capture: the page as the server sees it, without running
// JavaScript. Stylesheets and images are inlined so the saved file stands alone. It is the
// fallback for links the browser extension did not capture.
package capture

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"net/url"
	"slices"
	"strings"

	"go.laravel.com/date"

	"app/services/fetch"
)

const (
	maxPageBytes     = 15 << 20
	maxResourceBytes = 5 << 20
	maxTotalBytes    = 25 << 20
	maxResources     = 100
)

type Capture struct {
	ContentType string
	Body        []byte
}

// Error is why a page cannot be captured.
type Error struct {
	// The status the page answered with, when it was outside 2xx.
	Status  int
	message string
}

var (
	ErrTooLarge    = &Error{message: "the page is too large"}
	ErrUnsupported = &Error{message: "the page's content type cannot be captured"}
)

func (e *Error) Error() string {
	if e.Status != 0 {
		return fmt.Sprintf("the page answered with status %d", e.Status)
	}

	return e.message
}

// IsPermanent reports that trying again will not help.
func (e *Error) IsPermanent() bool {
	if e.Status != 0 {
		return e.Status >= 400 && e.Status < 500
	}

	return true
}

// Page captures the page at pageURL: a PDF as it is, an HTML page as self-contained UTF-8 HTML.
func Page(ctx context.Context, fetcher *fetch.Fetcher, pageURL string) (*Capture, error) {
	page, err := fetcher.Get(ctx, pageURL, maxPageBytes)
	if err != nil {
		return nil, err
	}
	if !page.IsSuccess() {
		return nil, &Error{Status: page.Status}
	}
	if page.Truncated {
		return nil, ErrTooLarge
	}

	switch mediaType(page) {
	case "application/pdf":
		return &Capture{ContentType: "application/pdf", Body: page.Body}, nil
	case "text/html", "application/xhtml+xml":
		source := lossy(page.Body)
		base, err := baseURL(source, page.FinalURL)
		if err != nil {
			return nil, err
		}
		header := fmt.Sprintf(
			`<meta charset="utf-8"><!-- Basic capture of %s at %d -->`,
			strings.ReplaceAll(pageURL, "--", "- -"),
			date.Now(ctx).Unix(),
		)
		rewritten, err := rewrite(source, base, fetchResources(ctx, fetcher, source, base), header)
		if err != nil {
			return nil, err
		}

		return &Capture{ContentType: "text/html; charset=utf-8", Body: []byte(rewritten)}, nil
	default:
		return nil, ErrUnsupported
	}
}

func mediaType(page *fetch.Fetched) string {
	if declared := page.MediaType(); declared != "" {
		return declared
	}

	head := strings.ToLower(lossy(page.Body[:min(len(page.Body), 512)]))
	switch {
	case strings.HasPrefix(string(page.Body), "%PDF-"):
		return "application/pdf"
	case strings.Contains(head, "<html"), strings.Contains(head, "<!doctype html"):
		return "text/html"
	default:
		return ""
	}
}

// baseURL is the URL that relative references resolve against: <base href> when the page has one.
func baseURL(source, pageURL string) (*url.URL, error) {
	page, err := url.Parse(pageURL)
	if err != nil || !page.IsAbs() {
		return nil, errors.New("the page URL is not valid")
	}

	for tag := range startTags(source) {
		if tag.Data != "base" {
			continue
		}
		href, found := attribute(tag.Attr, "href")
		if !found || strings.TrimSpace(href) == "" {
			continue
		}
		if base, err := page.Parse(strings.TrimSpace(href)); err == nil {
			return base, nil
		}

		break
	}

	return page, nil
}

// resources are the stylesheets and images of a page, keyed by absolute URL.
type resources struct {
	stylesheets map[string]string
	// As data: URIs.
	images map[string]string
}

// fetchResources fetches the page's stylesheets and images within a budget.
func fetchResources(ctx context.Context, fetcher *fetch.Fetcher, source string, base *url.URL) resources {
	stylesheets, images := referenced(source, base)

	found := resources{stylesheets: map[string]string{}, images: map[string]string{}}
	count, total := 0, 0
	for i, resource := range slices.Concat(stylesheets, images) {
		if count >= maxResources || total >= maxTotalBytes {
			break
		}
		count++
		// A resource that cannot be fetched stays a link: the capture is still worth keeping.
		fetched, err := fetcher.Get(ctx, resource, maxResourceBytes)
		if err != nil {
			continue
		}
		if !fetched.IsSuccess() || fetched.Truncated || total+len(fetched.Body) > maxTotalBytes {
			continue
		}
		total += len(fetched.Body)

		if i < len(stylesheets) {
			found.stylesheets[resource] = absolutizeCSS(lossy(fetched.Body), fetched.FinalURL)
		} else if strings.HasPrefix(fetched.MediaType(), "image/") {
			found.images[resource] = dataURI(fetched.MediaType(), fetched.Body)
		}
	}

	return found
}

// referenced lists the absolute URLs of the page's stylesheets and images, in document order,
// without repeats.
func referenced(source string, base *url.URL) (stylesheets, images []string) {
	for tag := range startTags(source) {
		switch tag.Data {
		case "link":
			href, found := attribute(tag.Attr, "href")
			rel, _ := attribute(tag.Attr, "rel")
			if !found || !isStylesheet(rel) {
				continue
			}
			if resolved, ok := absolute(base, href); ok && !slices.Contains(stylesheets, resolved) {
				stylesheets = append(stylesheets, resolved)
			}
		case "img":
			src, found := attribute(tag.Attr, "src")
			if !found || strings.HasPrefix(strings.TrimSpace(src), "data:") {
				continue
			}
			if resolved, ok := absolute(base, src); ok && !slices.Contains(images, resolved) {
				images = append(images, resolved)
			}
		}
	}

	return stylesheets, images
}

func isStylesheet(rel string) bool {
	return slices.Contains(strings.Fields(strings.ToLower(rel)), "stylesheet")
}

func absolute(base *url.URL, reference string) (string, bool) {
	reference = strings.TrimSpace(reference)
	if reference == "" || strings.HasPrefix(strings.ToLower(reference), "javascript:") {
		return "", false
	}
	resolved, err := base.Parse(reference)
	if err != nil {
		return "", false
	}

	return resolved.String(), true
}

// absolutizeCSS makes url(...) references absolute against the stylesheet's own URL, so they
// keep working once the stylesheet is inlined in the page.
func absolutizeCSS(css, sheetURL string) string {
	sheet, err := url.Parse(sheetURL)
	if err != nil || !sheet.IsAbs() {
		return css
	}

	var out strings.Builder
	rest := css
	for {
		start := strings.Index(rest, "url(")
		if start < 0 {
			break
		}
		before, after := rest[:start+4], rest[start+4:]
		out.WriteString(before)
		end := strings.Index(after, ")")
		if end < 0 {
			rest = after
			break
		}
		reference := strings.Trim(strings.TrimSpace(after[:end]), `"'`)
		if strings.HasPrefix(reference, "data:") || strings.HasPrefix(reference, "#") {
			out.WriteString(after[:end])
		} else {
			resolved := reference
			if joined, err := sheet.Parse(reference); err == nil {
				resolved = joined.String()
			}
			out.WriteString(`"` + strings.ReplaceAll(resolved, `"`, "%22") + `"`)
		}
		rest = after[end:]
	}
	out.WriteString(rest)

	return out.String()
}

func dataURI(mediaType string, contents []byte) string {
	return "data:" + mediaType + ";base64," + base64.StdEncoding.EncodeToString(contents)
}

func lossy(contents []byte) string {
	return strings.ToValidUTF8(string(contents), "�")
}
