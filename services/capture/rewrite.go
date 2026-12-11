package capture

import (
	"iter"
	"net/url"
	"slices"
	"strings"

	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"
)

// elements yields the elements of the page, in document order.
func elements(doc *html.Node) iter.Seq[*html.Node] {
	return func(yield func(*html.Node) bool) {
		for node := range doc.Descendants() {
			if node.Type == html.ElementNode && !yield(node) {
				return
			}
		}
	}
}

// rewrite removes scripts and event handlers from the page, makes its references absolute, and
// inlines the fetched stylesheets and images.
func rewrite(doc *html.Node, base *url.URL, found resources) {
	for _, node := range slices.Collect(elements(doc)) {
		if isDropped(node) {
			node.Parent.RemoveChild(node)
			continue
		}
		node.Attr = slices.DeleteFunc(node.Attr, func(attribute html.Attribute) bool {
			return len(attribute.Key) > 2 && strings.HasPrefix(attribute.Key, "on")
		})

		switch node.Data {
		case "link":
			rel, _ := attribute(node, "rel")
			href, _ := attribute(node, "href")
			resolved, _ := absolute(base, href)
			if css, fetched := found.stylesheets[resolved]; fetched && isStylesheet(rel) {
				inlineStylesheet(node, css)
				continue
			}
		case "img":
			src, _ := attribute(node, "src")
			resolved, _ := absolute(base, src)
			if data, fetched := found.images[resolved]; fetched {
				setAttribute(node, "src", data)
				removeAttribute(node, "srcset")
				continue
			}
		}
		absolutize(node, base)
	}
}

func isDropped(node *html.Node) bool {
	switch node.Data {
	case "script", "noscript", "iframe", "base":
		return true
	case "meta":
		_, charset := attribute(node, "charset")
		equiv, _ := attribute(node, "http-equiv")

		return charset || strings.EqualFold(equiv, "content-type")
	case "link":
		rel, _ := attribute(node, "rel")

		return slices.ContainsFunc(strings.Fields(strings.ToLower(rel)), func(token string) bool {
			return token == "preload" || token == "modulepreload" || token == "prefetch"
		})
	default:
		return false
	}
}

// inlineStylesheet turns a <link> into a <style> with the stylesheet's text.
func inlineStylesheet(link *html.Node, css string) {
	media, found := attribute(link, "media")
	link.Data, link.DataAtom, link.Attr = "style", atom.Style, nil
	if found {
		setAttribute(link, "media", media)
	}
	// The text of a <style> is written as it is, so it must not close the element.
	link.AppendChild(&html.Node{Type: html.TextNode, Data: strings.ReplaceAll(css, "</style", `<\/style`)})
}

func absolutize(node *html.Node, base *url.URL) {
	for _, name := range []string{"href", "src"} {
		value, present := attribute(node, name)
		if !present {
			continue
		}
		trimmed := strings.TrimSpace(value)
		if strings.HasPrefix(strings.ToLower(trimmed), "javascript:") {
			removeAttribute(node, name)
			continue
		}
		if trimmed == "" || strings.HasPrefix(trimmed, "#") || strings.HasPrefix(trimmed, "data:") {
			continue
		}
		if resolved, ok := absolute(base, trimmed); ok {
			setAttribute(node, name, resolved)
		}
	}
}

// prepend puts <meta charset="utf-8"> and a comment first in the page's <head>, which the
// parser makes sure exists.
func prepend(doc *html.Node, comment string) {
	for node := range elements(doc) {
		if node.Data != "head" {
			continue
		}
		charset := &html.Node{Type: html.ElementNode, Data: "meta", DataAtom: atom.Meta}
		setAttribute(charset, "charset", "utf-8")
		node.InsertBefore(&html.Node{Type: html.CommentNode, Data: comment}, node.FirstChild)
		node.InsertBefore(charset, node.FirstChild)

		return
	}
}

// Attributes with a namespace (xlink:href in an inline SVG) are not the ones the rules are about.
func attributeIndex(node *html.Node, name string) int {
	return slices.IndexFunc(node.Attr, func(attribute html.Attribute) bool {
		return attribute.Namespace == "" && attribute.Key == name
	})
}

func attribute(node *html.Node, name string) (string, bool) {
	if i := attributeIndex(node, name); i >= 0 {
		return node.Attr[i].Val, true
	}

	return "", false
}

func setAttribute(node *html.Node, name, value string) {
	if i := attributeIndex(node, name); i >= 0 {
		node.Attr[i].Val = value

		return
	}
	node.Attr = append(node.Attr, html.Attribute{Key: name, Val: value})
}

func removeAttribute(node *html.Node, name string) {
	node.Attr = slices.DeleteFunc(node.Attr, func(attribute html.Attribute) bool {
		return attribute.Namespace == "" && attribute.Key == name
	})
}
