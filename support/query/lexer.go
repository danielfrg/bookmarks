package query

import (
	"strings"
	"unicode"
)

type kind int

const (
	termToken kind = iota
	phraseToken
	tagToken
	keywordToken
	andToken
	orToken
	notToken
	leftParenToken
	rightParenToken
	endToken
)

type token struct {
	kind  kind
	value string
	// Character offset in the trimmed query.
	position int
}

// lex tokenizes a query leniently: a lone "#" or "!" is dropped, an unclosed quote runs to the end
// of the input, and a bare word stops at any of ( ) " ' # !. The last token is always endToken.
func lex(query string) []token {
	chars := []rune(strings.TrimSpace(query))
	tokens := []token{}
	index := 0

	for index < len(chars) {
		if unicode.IsSpace(chars[index]) {
			index++
			continue
		}

		start := index
		switch char := chars[index]; char {
		case '(':
			tokens = append(tokens, token{leftParenToken, "(", start})
			index++
		case ')':
			tokens = append(tokens, token{rightParenToken, ")", start})
			index++
		case '"', '\'':
			index++
			tokens = append(tokens, token{phraseToken, takePhrase(chars, &index, char), start})
		case '#', '!':
			index++
			name := takeWhile(chars, &index, func(c rune) bool {
				return !unicode.IsSpace(c) && !strings.ContainsRune(`()"'`, c)
			})
			if name == "" {
				continue
			}
			if char == '#' {
				tokens = append(tokens, token{tagToken, name, start})
			} else {
				tokens = append(tokens, token{keywordToken, name, start})
			}
		default:
			word := takeWhile(chars, &index, func(c rune) bool {
				return !unicode.IsSpace(c) && !strings.ContainsRune(`()"'#!`, c)
			})
			tokens = append(tokens, token{wordKind(word), word, start})
		}
	}

	return append(tokens, token{endToken, "", len(chars)})
}

func wordKind(word string) kind {
	switch strings.ToLower(word) {
	case "and":
		return andToken
	case "or":
		return orToken
	case "not":
		return notToken
	default:
		return termToken
	}
}

func takePhrase(chars []rune, index *int, quote rune) string {
	var phrase strings.Builder
	for *index < len(chars) && chars[*index] != quote {
		if chars[*index] != '\\' {
			phrase.WriteRune(chars[*index])
			*index++
			continue
		}
		*index++
		if *index < len(chars) {
			phrase.WriteRune(unescape(chars[*index]))
			*index++
		}
	}
	if *index < len(chars) {
		*index++
	}

	return phrase.String()
}

func unescape(char rune) rune {
	switch char {
	case 'n':
		return '\n'
	case 't':
		return '\t'
	case 'r':
		return '\r'
	default:
		return char
	}
}

func takeWhile(chars []rune, index *int, keep func(rune) bool) string {
	start := *index
	for *index < len(chars) && keep(chars[*index]) {
		*index++
	}

	return string(chars[start:*index])
}
