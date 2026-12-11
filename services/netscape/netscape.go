// Package netscape reads and writes the Netscape bookmark file format, which browsers and other
// bookmark managers read and write.
package netscape

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"golang.org/x/net/html"

	"app/models"
)

// Notes have no place in the format, so they travel inside the description between these.
const (
	notesOpen  = "[bookmarks-notes]"
	notesClose = "[/bookmarks-notes]"
)

// Entry is one bookmark of a file.
type Entry struct {
	URL         string
	Title       string
	Description string
	Notes       string
	Tags        []string
	Unread      bool
	Added       *time.Time
	Modified    *time.Time
}

// Parse returns every <A> of the file, in order. Real exports are not well-formed HTML, so this
// reads what is there and never fails.
func Parse(source string) []Entry {
	document, err := html.Parse(strings.NewReader(source))
	if err != nil {
		return []Entry{}
	}

	file := &reading{entries: []Entry{}}
	file.walk(document)
	file.finish()

	return file.entries
}

type reading struct {
	entries       []Entry
	current       *Entry
	inLink        bool
	inDescription bool
}

func (r *reading) walk(node *html.Node) {
	r.open(node)
	for child := node.FirstChild; child != nil; child = child.NextSibling {
		r.walk(child)
	}
	r.close(node)
}

func (r *reading) open(node *html.Node) {
	switch node.Type {
	case html.ElementNode:
		switch node.Data {
		case "a":
			r.finish()
			r.current = entry(node)
			r.inLink, r.inDescription = true, false
		case "dd":
			r.inLink, r.inDescription = false, r.current != nil
		case "dt", "dl", "h3":
			r.finish()
			r.inLink, r.inDescription = false, false
		}
	case html.TextNode:
		if r.current == nil {
			return
		}
		if r.inLink {
			r.current.Title += node.Data
		} else if r.inDescription {
			r.current.Description += node.Data
		}
	}
}

func (r *reading) close(node *html.Node) {
	if node.Type != html.ElementNode {
		return
	}

	switch node.Data {
	case "a":
		r.inLink = false
	case "dl":
		r.finish()
		r.inDescription = false
	}
}

func (r *reading) finish() {
	if r.current == nil {
		return
	}
	entry := r.current
	r.current = nil

	entry.Title = strings.TrimSpace(entry.Title)

	description, notes := strings.TrimSpace(entry.Description), ""
	if before, rest, found := strings.Cut(description, notesOpen); found {
		description = before
		notes, _, _ = strings.Cut(rest, notesClose)
	}
	entry.Description, entry.Notes = strings.TrimSpace(description), notes

	r.entries = append(r.entries, *entry)
}

func entry(link *html.Node) *Entry {
	entry := &Entry{Tags: []string{}}
	seen := map[string]bool{}
	for _, attribute := range link.Attr {
		if seen[attribute.Key] {
			continue
		}
		seen[attribute.Key] = true

		switch attribute.Key {
		case "href":
			entry.URL = strings.TrimSpace(attribute.Val)
		case "tags":
			for tag := range strings.SplitSeq(attribute.Val, ",") {
				if tag = strings.TrimSpace(tag); tag != "" {
					entry.Tags = append(entry.Tags, tag)
				}
			}
		case "toread":
			entry.Unread = attribute.Val == "1"
		case "add_date":
			entry.Added = unixTime(attribute.Val)
		case "last_modified":
			entry.Modified = unixTime(attribute.Val)
		}
	}

	return entry
}

// The last second of the year 9999, after which a time has no standard text form.
const maxSeconds = 253402300799

// unixTime reads a Unix time in seconds; some exporters write milliseconds or microseconds
// instead.
func unixTime(value string) *time.Time {
	seconds, err := strconv.ParseInt(strings.TrimSpace(value), 10, 64)
	if err != nil || seconds <= 0 {
		return nil
	}

	switch {
	case seconds >= 1_000_000_000_000_000:
		seconds /= 1_000_000
	case seconds >= 100_000_000_000:
		seconds /= 1_000
	}
	if seconds > maxSeconds {
		return nil
	}

	at := time.Unix(seconds, 0).UTC()

	return &at
}

// Render writes the bookmarks (with their tags loaded) as a Netscape file.
func Render(bookmarks []models.Bookmark) string {
	var out strings.Builder
	out.WriteString("<!DOCTYPE NETSCAPE-Bookmark-file-1>\n" +
		"<META HTTP-EQUIV=\"Content-Type\" CONTENT=\"text/html; charset=UTF-8\">\n" +
		"<TITLE>Bookmarks</TITLE>\n" +
		"<H1>Bookmarks</H1>\n" +
		"<DL><p>\n")

	for i := range bookmarks {
		bookmark := &bookmarks[i]

		title := bookmark.Title
		if title == "" {
			title = bookmark.URL
		}
		tags := bookmark.TagNames()
		for i, tag := range tags {
			tags[i] = escape(tag)
		}
		unread := 0
		if bookmark.Unread {
			unread = 1
		}
		fmt.Fprintf(&out,
			"<DT><A HREF=\"%s\" ADD_DATE=\"%d\" LAST_MODIFIED=\"%d\" PRIVATE=\"1\" TOREAD=\"%d\" TAGS=\"%s\">%s</A>\n",
			escape(bookmark.URL),
			bookmark.CreatedAt.Unix(),
			bookmark.UpdatedAt.Unix(),
			unread,
			strings.Join(tags, ","),
			escape(title),
		)

		description := escape(bookmark.Description)
		if bookmark.Notes != "" {
			description += notesOpen + escape(bookmark.Notes) + notesClose
		}
		if description != "" {
			out.WriteString("<DD>" + description + "\n")
		}
	}
	out.WriteString("</DL><p>\n")

	return out.String()
}

var escaper = strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;", `"`, "&quot;", "'", "&#39;")

func escape(text string) string {
	return escaper.Replace(text)
}
