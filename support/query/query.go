// Package query is the search query language: words, "quoted phrases" (single or double quotes,
// backslash escapes), #tag, !keyword, case-insensitive and/or/not, parentheses, and an implicit
// AND between adjacent operands. Precedence is NOT > AND > OR; AND and OR are left-associative.
package query

import (
	"fmt"
	"strings"
	"unicode"
)

// MaxLength is the longest accepted query, in characters.
const MaxLength = 1024

// Expr is a parsed query. Its String is the canonical, fully parenthesised form:
// (and a (or #b !unread)), phrases quoted. A nil Expr is a query with nothing in it.
type Expr interface {
	fmt.Stringer
	expr()
}

// Term is a free-text word, or a quoted phrase. The text keeps its original case.
type Term struct {
	Text   string
	Phrase bool
}

// Tag is a tag by name, lower-cased, without the "#".
type Tag struct{ Name string }

// Keyword is a special keyword such as "unread", lower-cased, without the "!".
type Keyword struct{ Name string }

type Not struct{ Inner Expr }

type And struct{ Left, Right Expr }

type Or struct{ Left, Right Expr }

func (Term) expr()    {}
func (Tag) expr()     {}
func (Keyword) expr() {}
func (Not) expr()     {}
func (And) expr()     {}
func (Or) expr()      {}

func (e Term) String() string {
	if e.Phrase {
		return quote(e.Text)
	}

	return e.Text
}

// quote writes a phrase in double quotes, escaping what would end it or not show: quotes,
// backslashes, control characters and combining marks.
func quote(text string) string {
	var quoted strings.Builder
	quoted.WriteByte('"')
	for _, c := range text {
		switch {
		case c == '"' || c == '\\':
			quoted.WriteByte('\\')
			quoted.WriteRune(c)
		case c == '\n':
			quoted.WriteString(`\n`)
		case c == '\t':
			quoted.WriteString(`\t`)
		case c == '\r':
			quoted.WriteString(`\r`)
		case c == 0:
			quoted.WriteString(`\0`)
		case !unicode.IsPrint(c) || unicode.In(c, unicode.Mn, unicode.Me, unicode.Other_Grapheme_Extend):
			fmt.Fprintf(&quoted, `\u{%x}`, c)
		default:
			quoted.WriteRune(c)
		}
	}
	quoted.WriteByte('"')

	return quoted.String()
}

func (e Tag) String() string     { return "#" + e.Name }
func (e Keyword) String() string { return "!" + e.Name }
func (e Not) String() string     { return fmt.Sprintf("(not %s)", e.Inner) }
func (e And) String() string     { return fmt.Sprintf("(and %s %s)", e.Left, e.Right) }
func (e Or) String() string      { return fmt.Sprintf("(or %s %s)", e.Left, e.Right) }

// AndAll joins the expressions that exist with AND, left to right. Nil when there are none.
func AndAll(parts ...Expr) Expr {
	var all Expr
	for _, part := range parts {
		switch {
		case part == nil:
		case all == nil:
			all = part
		default:
			all = And{Left: all, Right: part}
		}
	}

	return all
}

// SyntaxError is a malformed query. The position is a character offset in the whitespace-trimmed query.
type SyntaxError struct {
	Message  string
	Position int
}

func (e *SyntaxError) Error() string {
	return fmt.Sprintf("%s at position %d", e.Message, e.Position)
}
