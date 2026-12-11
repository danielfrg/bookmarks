// Package metadata reads a page's descriptive metadata from its <head>.
package metadata

import (
	"context"
	"fmt"
	"net/url"
	"strings"
	"time"

	"go.laravel.com/cache"
	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"

	"app/services/fetch"
)

const maxPageBytes = 5 << 20

type Metadata struct {
	Title           string `json:"title"`
	Description     string `json:"description"`
	PreviewImageURL string `json:"preview_image_url"`
}

// Fetch fetches pageURL and reads its metadata. A status outside 2xx is an error.
func Fetch(ctx context.Context, fetcher *fetch.Fetcher, pageURL string) (Metadata, error) {
	page, err := fetcher.Get(ctx, pageURL, maxPageBytes)
	if err != nil {
		return Metadata{}, err
	}
	if !page.IsSuccess() {
		return Metadata{}, fmt.Errorf("the page answered with status %d", page.Status)
	}

	return Parse(strings.ToValidUTF8(string(page.Body), "�"), page.FinalURL), nil
}

// Lookup is Fetch for a form that asks again as its URL is typed: the answer is remembered for
// a while, and a page that cannot be fetched has no metadata.
func Lookup(ctx context.Context, fetcher *fetch.Fetcher, pageURL string) Metadata {
	found, _ := cache.Remember(ctx, "page-metadata:"+pageURL, 10*time.Minute, func(ctx context.Context) (Metadata, error) {
		return Fetch(ctx, fetcher, pageURL)
	})

	return found
}

// Parse reads the title, the description (description, else og:description) and the preview
// image (og:image, made absolute against baseURL).
func Parse(source, baseURL string) Metadata {
	document, err := html.Parse(strings.NewReader(source))
	if err != nil {
		return Metadata{}
	}

	var metadata Metadata
	var ogDescription string
	titled := false
	for head := range document.Descendants() {
		if head.Type != html.ElementNode || head.DataAtom != atom.Head {
			continue
		}
		for node := range head.Descendants() {
			if node.Type != html.ElementNode {
				continue
			}
			switch node.DataAtom {
			case atom.Title:
				if !titled {
					metadata.Title, titled = strings.Join(strings.Fields(text(node)), " "), true
				}
			case atom.Meta:
				name := strings.ToLower(attribute(node, "name"))
				property := strings.ToLower(attribute(node, "property"))
				content := attribute(node, "content")

				switch {
				case name == "description" && metadata.Description == "":
					metadata.Description = content
				case (property == "og:description" || name == "og:description") && ogDescription == "":
					ogDescription = content
				case (property == "og:image" || name == "og:image") && metadata.PreviewImageURL == "" && content != "":
					metadata.PreviewImageURL = absolute(baseURL, content)
				}
			}
		}
	}
	if metadata.Description == "" {
		metadata.Description = ogDescription
	}

	return metadata
}

func text(node *html.Node) string {
	var text strings.Builder
	for child := range node.Descendants() {
		if child.Type == html.TextNode {
			text.WriteString(child.Data)
		}
	}

	return text.String()
}

func attribute(node *html.Node, name string) string {
	for _, attribute := range node.Attr {
		if attribute.Namespace == "" && attribute.Key == name {
			return strings.TrimSpace(attribute.Val)
		}
	}

	return ""
}

func absolute(baseURL, reference string) string {
	base, err := url.Parse(baseURL)
	if err != nil || !base.IsAbs() {
		return reference
	}
	resolved, err := base.Parse(reference)
	if err != nil {
		return reference
	}

	return resolved.String()
}
