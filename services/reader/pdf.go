package reader

import (
	"bytes"
	"math"
	"strings"

	"github.com/ledongthuc/pdf"
)

func fromPDF(contents []byte) (markdown string, err error) {
	// The PDF library can panic on malformed files...
	defer func() {
		if recover() != nil {
			markdown, err = "", ErrFailed
		}
	}()

	document, err := pdf.NewReader(bytes.NewReader(contents), int64(len(contents)))
	if err != nil {
		return "", ErrFailed
	}

	var text strings.Builder
	for number := 1; number <= document.NumPage(); number++ {
		page := document.Page(number)
		if page.V.IsNull() {
			continue
		}
		text.WriteString(pageText(page.Content().Text))
		text.WriteString("\n\n")
	}

	markdown = paragraphs(strings.ToValidUTF8(text.String(), "\uFFFD"))
	if markdown == "" {
		return "", ErrNoContent
	}

	return markdown, nil
}

// A PDF page has no lines or paragraphs, only positioned glyphs. A glyph that moves down starts a
// line, one that moves further than a line (or back up, to another column) starts a paragraph,
// and a horizontal gap is a space. Fonts without widths give no usable horizontal positions, so
// their gaps are not looked at.
func pageText(glyphs []pdf.Text) string {
	var text strings.Builder
	var last pdf.Text
	for i, glyph := range glyphs {
		if i > 0 {
			size := math.Max(glyph.FontSize, last.FontSize)
			drop := last.Y - glyph.Y
			gap := glyph.X - (last.X + last.W)

			switch {
			case drop > 1.5*size || drop < -0.5*size:
				text.WriteString("\n\n")
			case drop > 0.5*size:
				text.WriteString("\n")
			case last.W > 0 && gap > 0.2*size && last.S != " " && glyph.S != " ":
				text.WriteString(" ")
			}
		}
		text.WriteString(glyph.S)
		last = glyph
	}

	return text.String()
}

// paragraphs joins consecutive non-blank lines into one paragraph, with a blank line between
// paragraphs.
func paragraphs(text string) string {
	var paragraphs, current []string
	lines := strings.Split(strings.ReplaceAll(text, "\r", "\n"), "\n")
	for _, line := range append(lines, "") {
		line = strings.TrimSpace(line)
		if line != "" {
			current = append(current, line)
			continue
		}
		if len(current) > 0 {
			paragraphs = append(paragraphs, strings.Join(current, " "))
			current = nil
		}
	}

	return strings.Join(paragraphs, "\n\n")
}
