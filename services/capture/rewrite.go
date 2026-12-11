package capture

import (
	"fmt"
	"io"
	"iter"
	"net/url"
	"slices"
	"strings"

	"golang.org/x/net/html"
)

// startTags yields the start tags of source, in document order.
func startTags(source string) iter.Seq[html.Token] {
	return func(yield func(html.Token) bool) {
		tokenizer := html.NewTokenizer(strings.NewReader(source))
		for {
			switch tokenizer.Next() {
			case html.ErrorToken:
				return
			case html.StartTagToken, html.SelfClosingTagToken:
				if !yield(tokenizer.Token()) {
					return
				}
			}
		}
	}
}

// rewrite returns the page with scripts and event handlers removed, references made absolute,
// and the fetched stylesheets and images inlined. header goes first in the <head>. What is not
// changed is copied as it was written.
func rewrite(source string, base *url.URL, found resources, header string) (string, error) {
	var out strings.Builder
	out.Grow(len(source))

	tokenizer := html.NewTokenizer(strings.NewReader(source))
	for {
		kind := tokenizer.Next()
		if kind == html.ErrorToken {
			break
		}
		raw := string(tokenizer.Raw())
		if kind != html.StartTagToken && kind != html.SelfClosingTagToken {
			out.WriteString(raw)
			continue
		}

		tag := tokenizer.Token()
		switch {
		case tag.Data == "script", tag.Data == "noscript", tag.Data == "iframe":
			skipElement(tokenizer, tag.Data)
		case tag.Data == "base", tag.Data == "meta" && declaresCharset(tag.Attr):
		default:
			out.WriteString(element(tag, raw, base, found))
			if tag.Data == "head" {
				out.WriteString(header)
			}
		}
	}
	if err := tokenizer.Err(); err != io.EOF {
		return "", fmt.Errorf("the page could not be rewritten: %w", err)
	}

	return out.String(), nil
}

// skipElement drops what follows the start tag of name, up to and including its end tag.
func skipElement(tokenizer *html.Tokenizer, name string) {
	for {
		switch tokenizer.Next() {
		case html.ErrorToken:
			return
		case html.EndTagToken:
			if closed, _ := tokenizer.TagName(); string(closed) == name {
				return
			}
		}
	}
}

func declaresCharset(attributes []html.Attribute) bool {
	if _, found := attribute(attributes, "charset"); found {
		return true
	}
	equiv, _ := attribute(attributes, "http-equiv")

	return strings.EqualFold(equiv, "content-type")
}

// element returns the start tag as it is kept: raw when nothing about it changes.
func element(tag html.Token, raw string, base *url.URL, found resources) string {
	kept := len(tag.Attr)
	tag.Attr = slices.DeleteFunc(slices.Clone(tag.Attr), func(attribute html.Attribute) bool {
		return len(attribute.Key) > 2 && strings.HasPrefix(attribute.Key, "on")
	})
	changed := len(tag.Attr) != kept

	switch tag.Data {
	case "link":
		rel, _ := attribute(tag.Attr, "rel")
		rel = strings.ToLower(rel)
		if slices.ContainsFunc(strings.Fields(rel), func(token string) bool {
			return token == "preload" || token == "modulepreload" || token == "prefetch"
		}) {
			return ""
		}
		href, _ := attribute(tag.Attr, "href")
		if resolved, ok := absolute(base, href); ok && isStylesheet(rel) {
			if css, fetched := found.stylesheets[resolved]; fetched {
				return style(tag.Attr, css)
			}
		}
	case "img":
		src, _ := attribute(tag.Attr, "src")
		if resolved, ok := absolute(base, src); ok {
			if data, fetched := found.images[resolved]; fetched {
				tag.Attr = setAttribute(tag.Attr, "src", data)
				tag.Attr = removeAttribute(tag.Attr, "srcset")

				return tag.String()
			}
		}
	}

	for _, name := range []string{"href", "src"} {
		value, present := attribute(tag.Attr, name)
		if !present {
			continue
		}
		trimmed := strings.TrimSpace(value)
		if strings.HasPrefix(strings.ToLower(trimmed), "javascript:") {
			tag.Attr, changed = removeAttribute(tag.Attr, name), true
			continue
		}
		if trimmed == "" || strings.HasPrefix(trimmed, "#") || strings.HasPrefix(trimmed, "data:") {
			continue
		}
		if resolved, ok := absolute(base, trimmed); ok && resolved != value {
			tag.Attr, changed = setAttribute(tag.Attr, name, resolved), true
		}
	}

	if !changed {
		return raw
	}

	return tag.String()
}

func style(attributes []html.Attribute, css string) string {
	media := ""
	if value, found := attribute(attributes, "media"); found {
		media = ` media="` + html.EscapeString(value) + `"`
	}

	return "<style" + media + ">" + strings.ReplaceAll(css, "</style", `<\/style`) + "</style>"
}

func attribute(attributes []html.Attribute, name string) (string, bool) {
	for _, attribute := range attributes {
		if attribute.Key == name {
			return attribute.Val, true
		}
	}

	return "", false
}

func setAttribute(attributes []html.Attribute, name, value string) []html.Attribute {
	for i := range attributes {
		if attributes[i].Key == name {
			attributes[i].Val = value

			return attributes
		}
	}

	return append(attributes, html.Attribute{Key: name, Val: value})
}

func removeAttribute(attributes []html.Attribute, name string) []html.Attribute {
	return slices.DeleteFunc(attributes, func(attribute html.Attribute) bool {
		return attribute.Key == name
	})
}
