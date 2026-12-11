package reader_test

import (
	"errors"
	"os"
	"strings"
	"testing"
	"unicode/utf8"

	"app/services/reader"
)

func fixture(t *testing.T, name string) []byte {
	t.Helper()

	contents, err := os.ReadFile("../../tests/feature/testdata/" + name)
	if err != nil {
		t.Fatal(err)
	}

	return contents
}

func TestAnArticleBecomesMarkdownWithoutItsSurroundings(t *testing.T) {
	text, err := reader.Extract("text/html", fixture(t, "article.html"), "https://example.com/post")
	if err != nil {
		t.Fatal(err)
	}

	for _, wanted := range []string{
		"## Why readable text matters",
		"[full deep dive article](https://example.com/deep-dive)",
	} {
		if !strings.Contains(text.Markdown, wanted) {
			t.Errorf("should contain %q:\n%s", wanted, text.Markdown)
		}
	}
	for _, unwanted := range []string{"About Us Menu", "Subscribe to our newsletter", "data:image", "!["} {
		if strings.Contains(text.Markdown, unwanted) {
			t.Errorf("should not contain %q", unwanted)
		}
	}
	if text.Title == "" {
		t.Error("the title is empty")
	}
	// The article body is about 430 words, heading and link text included.
	if text.WordCount < 387 || text.WordCount > 473 {
		t.Errorf("word count %d", text.WordCount)
	}
}

func TestAPDFBecomesParagraphs(t *testing.T) {
	text, err := reader.Extract("application/pdf", fixture(t, "hello.pdf"), "")
	if err != nil {
		t.Fatal(err)
	}

	if !strings.Contains(text.Markdown, "Hello reader") {
		t.Error(text.Markdown)
	}
}

func TestContentThatCannotBeReadIsAnError(t *testing.T) {
	pdf := fixture(t, "hello.pdf")
	navigation := `<html><body><nav><a href="/">Home</a><a href="/about">About</a></nav></body></html>`

	if _, err := reader.Extract("text/html", nil, "https://example.com/"); !errors.Is(err, reader.ErrNoContent) {
		t.Errorf("an empty page: %v", err)
	}
	if _, err := reader.Extract("text/html", []byte(navigation), "https://example.com/"); !errors.Is(err, reader.ErrNoContent) {
		t.Errorf("a page with only navigation: %v", err)
	}
	if _, err := reader.Extract("image/png", []byte("\x89PNG"), "https://example.com/"); !errors.Is(err, reader.ErrUnsupported) {
		t.Errorf("an image: %v", err)
	}
	if _, err := reader.Extract("application/pdf", pdf[:len(pdf)/2], ""); err == nil {
		t.Error("half a PDF was read")
	}
	if _, err := reader.Extract("application/pdf", []byte("not a pdf at all"), ""); err == nil {
		t.Error("something that is not a PDF was read")
	}
}

func TestWordsAreCountedWithoutLinkTargetsOrMarkup(t *testing.T) {
	if count := reader.CountWords("# Title\n\n- one [two](https://example.com/a b) three\n\n> | --- |"); count != 4 {
		t.Errorf("counted %d words", count)
	}
	if count := reader.CountWords(""); count != 0 {
		t.Errorf("counted %d words in nothing", count)
	}
}

func TestTextIsPagedAtParagraphBreaks(t *testing.T) {
	text := "first paragraph\n\nsecond paragraph\n\nthird"
	length := utf8.RuneCountInString(text)

	all := reader.Page(text, 0, 0)
	if all.Markdown != text || all.TotalChars != length || all.NextOffset != nil {
		t.Errorf("everything: %+v", all)
	}

	first := reader.Page(text, 0, 20)
	if first.Markdown != "first paragraph\n\n" || first.NextOffset == nil || *first.NextOffset != 17 {
		t.Errorf("first page: %+v", first)
	}

	second := reader.Page(text, 17, 20)
	if second.Markdown != "second paragraph\n\n" || second.NextOffset == nil {
		t.Fatalf("second page: %+v", second)
	}
	last := reader.Page(text, *second.NextOffset, 20)
	if last.Markdown != "third" || last.NextOffset != nil {
		t.Errorf("last page: %+v", last)
	}

	// No paragraph break in the window: cut at the limit, counted in characters.
	cut := reader.Page("ééééé ééééé", 0, 4)
	if cut.Markdown != "éééé" || cut.NextOffset == nil || *cut.NextOffset != 4 {
		t.Errorf("cut: %+v", cut)
	}

	if end := reader.Page(text, length, 10); end == nil || end.Markdown != "" {
		t.Errorf("at the end: %+v", end)
	}
	if past := reader.Page(text, length+1, 10); past != nil {
		t.Errorf("past the end: %+v", past)
	}
}
