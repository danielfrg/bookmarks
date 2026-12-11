package netscape_test

import (
	"reflect"
	"testing"
	"time"

	"app/models"
	"app/services/netscape"
)

const file = `<!DOCTYPE NETSCAPE-Bookmark-file-1>
<META HTTP-EQUIV="Content-Type" CONTENT="text/html; charset=UTF-8">
<TITLE>Bookmarks</TITLE>
<H1>Bookmarks</H1>
<DL><p>
<DT><H3>Folder</H3>
<DL><p>
<DT><A HREF="https://example.com/a" ADD_DATE="1700000000" LAST_MODIFIED="1700000500" TOREAD="1" TAGS="rust, web ,">First &amp; best</A>
<DD>A description[bookmarks-notes]Some **notes**[/bookmarks-notes]
<DT><A HREF="https://example.com/b" ADD_DATE="1700000000000">Second</A>
</DL><p>
<DT><A HREF=" https://example.com/c ">Third</A>
<DD>Only a description
</DL><p>
`

func at(seconds int64) *time.Time {
	at := time.Unix(seconds, 0).UTC()

	return &at
}

func TestEveryLinkIsReadInOrder(t *testing.T) {
	entries := netscape.Parse(file)

	want := []netscape.Entry{
		{
			URL:         "https://example.com/a",
			Title:       "First & best",
			Description: "A description",
			Notes:       "Some **notes**",
			Tags:        []string{"rust", "web"},
			Unread:      true,
			Added:       at(1_700_000_000),
			Modified:    at(1_700_000_500),
		},
		{
			URL:   "https://example.com/b",
			Title: "Second",
			Tags:  []string{},
			// Written in milliseconds by some exporters...
			Added: at(1_700_000_000),
		},
		{
			URL:         "https://example.com/c",
			Title:       "Third",
			Description: "Only a description",
			Tags:        []string{},
		},
	}
	if !reflect.DeepEqual(entries, want) {
		t.Errorf("read %+v", entries)
	}
}

func TestAFileWithoutLinksHasNoEntries(t *testing.T) {
	if entries := netscape.Parse(""); len(entries) != 0 {
		t.Errorf("an empty file has %+v", entries)
	}
	if entries := netscape.Parse("<html><body><p>Not bookmarks</p></body></html>"); len(entries) != 0 {
		t.Errorf("a page has %+v", entries)
	}
}

func TestBadDatesAreIgnored(t *testing.T) {
	entries := netscape.Parse(`<DL><DT><A HREF="https://example.com/" ADD_DATE="soon" LAST_MODIFIED="0">x</A></DL>`)

	if entries[0].Added != nil || entries[0].Modified != nil {
		t.Errorf("read %+v", entries[0])
	}
}

func TestBookmarksAreWrittenAsAFile(t *testing.T) {
	added := time.Unix(1_700_000_000, 0).UTC()
	modified := time.Unix(1_700_000_500, 0).UTC()

	rendered := netscape.Render([]models.Bookmark{
		{
			URL:         "https://example.com/a?x=1&y=2",
			Title:       `First <& "best">`,
			Description: "It's a description",
			Notes:       "Some **notes**",
			Unread:      true,
			CreatedAt:   added,
			UpdatedAt:   modified,
			Tags:        []models.Tag{{Name: "web"}, {Name: "go"}},
		},
		{URL: "https://example.com/b", CreatedAt: added, UpdatedAt: added},
	})

	want := `<!DOCTYPE NETSCAPE-Bookmark-file-1>
<META HTTP-EQUIV="Content-Type" CONTENT="text/html; charset=UTF-8">
<TITLE>Bookmarks</TITLE>
<H1>Bookmarks</H1>
<DL><p>
<DT><A HREF="https://example.com/a?x=1&amp;y=2" ADD_DATE="1700000000" LAST_MODIFIED="1700000500" PRIVATE="1" TOREAD="1" TAGS="go,web">First &lt;&amp; &quot;best&quot;&gt;</A>
<DD>It&#39;s a description[bookmarks-notes]Some **notes**[/bookmarks-notes]
<DT><A HREF="https://example.com/b" ADD_DATE="1700000000" LAST_MODIFIED="1700000000" PRIVATE="1" TOREAD="0" TAGS="">https://example.com/b</A>
</DL><p>
`
	if rendered != want {
		t.Errorf("rendered:\n%s", rendered)
	}
}
