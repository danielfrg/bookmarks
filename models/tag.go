package models

import (
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

type Tag struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`

	Bookmarks      []Bookmark `json:"bookmarks,omitzero" model:"belongs_to_many"`
	BookmarksCount *int       `json:"bookmarks_count,omitzero" model:"count"`
}

const MaxTagLength = 64

// NormalizeTagNames splits every entry on commas and whitespace, lower-cases, drops empty and
// over-long names, de-duplicates and sorts.
func NormalizeTagNames(entries ...string) []string {
	names := []string{}
	for _, entry := range entries {
		parts := strings.FieldsFunc(entry, func(c rune) bool {
			return c == ',' || unicode.IsSpace(c)
		})
		for _, part := range parts {
			name := strings.ToLower(part)
			if utf8.RuneCountInString(name) <= MaxTagLength {
				names = append(names, name)
			}
		}
	}
	slices.Sort(names)

	return slices.Compact(names)
}
