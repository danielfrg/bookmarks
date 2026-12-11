// Package reader extracts reader text: readable markdown from a saved archive (an HTML page or
// a PDF), so it can be searched and read by agents.
package reader

import (
	"errors"
	"net/url"
	"slices"
	"strings"
	"unicode"

	"codeberg.org/readeck/go-readability/v2"
	htmltomarkdown "github.com/JohannesKaufmann/html-to-markdown/v2"
	"golang.org/x/net/html"
)

const (
	// Fewer words than this is not readable content.
	minWordCount  = 20
	maxInputBytes = 50 << 20
)

var (
	ErrNoContent   = errors.New("no readable content")
	ErrUnsupported = errors.New("unsupported content type")
	ErrFailed      = errors.New("text could not be extracted")
)

type Extracted struct {
	Title     string
	Markdown  string
	WordCount int
}

// Extract converts an archive's contents to markdown. pageURL resolves relative links in HTML.
// CPU-bound: keep it off request paths.
func Extract(contentType string, contents []byte, pageURL string) (*Extracted, error) {
	if len(contents) > maxInputBytes {
		return nil, ErrFailed
	}

	var title, markdown string
	var err error
	switch contentType {
	case "text/html", "application/xhtml+xml":
		title, markdown, err = fromHTML(contents, pageURL)
	case "application/pdf":
		markdown, err = fromPDF(contents)
	default:
		return nil, ErrUnsupported
	}
	if err != nil {
		return nil, err
	}

	wordCount := CountWords(markdown)
	if wordCount < minWordCount {
		return nil, ErrNoContent
	}

	return &Extracted{Title: title, Markdown: markdown, WordCount: wordCount}, nil
}

func fromHTML(contents []byte, pageURL string) (title, markdown string, err error) {
	source := strings.ToValidUTF8(string(contents), "�")
	if strings.TrimSpace(source) == "" {
		return "", "", ErrNoContent
	}

	base, err := url.Parse(pageURL)
	if err != nil || base.Scheme == "" || base.Host == "" {
		return "", "", ErrNoContent
	}

	document, err := html.Parse(strings.NewReader(source))
	if err != nil {
		return "", "", ErrFailed
	}
	removeMedia(document)

	article, err := readability.FromDocument(document, base)
	if err != nil || article.Node == nil {
		return "", "", ErrNoContent
	}

	converted, err := htmltomarkdown.ConvertNode(article.Node)
	if err != nil {
		return "", "", ErrFailed
	}

	return strings.TrimSpace(article.Title()), strings.TrimSpace(string(converted)), nil
}

var mediaElements = []string{"img", "picture", "svg", "video", "audio", "canvas"}

// Single-file archives inline images as data: URIs. Reader text is text only, so media elements
// go before the article is looked for, which also keeps the output small.
func removeMedia(node *html.Node) {
	for child := node.FirstChild; child != nil; {
		next := child.NextSibling
		if child.Type == html.ElementNode && slices.Contains(mediaElements, child.Data) {
			node.RemoveChild(child)
		} else {
			removeMedia(child)
		}
		child = next
	}
}

// CountWords counts whitespace-separated words, ignoring link targets and tokens that are only
// markdown punctuation ("#", "-", ">", "|").
func CountWords(markdown string) int {
	var withoutTargets strings.Builder
	rest := markdown
	for {
		start := strings.Index(rest, "](")
		if start < 0 {
			break
		}
		withoutTargets.WriteString(rest[:start+1])

		end := strings.IndexByte(rest[start:], ')')
		if end < 0 {
			rest = ""
			break
		}
		rest = rest[start+end+1:]
	}
	withoutTargets.WriteString(rest)

	count := 0
	for _, token := range strings.Fields(withoutTargets.String()) {
		if strings.ContainsFunc(token, isAlphanumeric) {
			count++
		}
	}

	return count
}

func isAlphanumeric(r rune) bool {
	return unicode.IsLetter(r) || unicode.IsNumber(r) || unicode.Is(unicode.Other_Alphabetic, r)
}

// TextPage is one page of reader text. Offsets and lengths count characters.
type TextPage struct {
	Markdown   string
	TotalChars int
	// NextOffset is nil on the last page.
	NextOffset *int
}

// Page returns up to maxChars characters of markdown from offset (0 returns the rest). A page
// that does not reach the end is cut after the last paragraph break in its window, when there is
// one. It is nil when offset is past the end.
func Page(markdown string, offset, maxChars int) *TextPage {
	chars := []rune(markdown)
	if offset < 0 || offset > len(chars) {
		return nil
	}

	rest := chars[offset:]
	if maxChars <= 0 || len(rest) <= maxChars {
		return &TextPage{Markdown: string(rest), TotalChars: len(chars)}
	}

	cut := maxChars
	for i := maxChars - 2; i >= 0; i-- {
		if rest[i] == '\n' && rest[i+1] == '\n' {
			cut = i + 2
			break
		}
	}
	next := offset + cut

	return &TextPage{Markdown: string(rest[:cut]), TotalChars: len(chars), NextOffset: &next}
}
