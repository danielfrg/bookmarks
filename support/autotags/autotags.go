// Package autotags reads auto-tagging rules: one per line, "<url-pattern> <tag> [<tag>...]",
// with "#" comments.
package autotags

import (
	"net/url"
	"slices"
	"strings"
	"unicode"

	"golang.org/x/net/idna"
)

// Tags returns the tags of every rule whose pattern matches rawURL, as written (not normalized).
//
// A pattern's host matches itself and its subdomains, its path and fragment are prefixes, and
// each of its query parameters must be in the URL (a parameter without a value matches any
// value). Nothing is case-sensitive, and a pattern's scheme is ignored.
func Tags(rules, rawURL string) []string {
	tags := []string{}

	target, err := url.Parse(strings.ToLower(rawURL))
	if err != nil || target.Scheme == "" || target.Hostname() == "" {
		return tags
	}
	host, have := asciiHost(target), target.Query()

	for line := range strings.SplitSeq(strings.ToLower(rules), "\n") {
		words := strings.Fields(withoutComment(line))
		if len(words) < 2 {
			continue
		}
		if !strings.Contains(words[0], "://") {
			words[0] = "//" + words[0]
		}
		pattern, err := url.Parse(words[0])
		if err != nil || pattern.Hostname() == "" {
			continue
		}
		// Not pattern.Query(): a parameter that cannot be read must not widen the rule.
		want, err := url.ParseQuery(pattern.RawQuery)
		if err != nil {
			continue
		}

		if isHostOrSubdomain(host, asciiHost(pattern)) &&
			strings.HasPrefix(target.Path, pattern.Path) &&
			strings.HasPrefix(target.Fragment, pattern.Fragment) &&
			hasParameters(have, want) {
			tags = append(tags, words[1:]...)
		}
	}

	return tags
}

// A comment starts at a "#" that begins the line or follows whitespace, so
// "example.com/#section" stays a pattern.
func withoutComment(line string) string {
	afterSpace := true
	for index, c := range line {
		if c == '#' && afterSpace {
			return line[:index]
		}
		afterSpace = unicode.IsSpace(c)
	}

	return line
}

// asciiHost is the host in its ASCII form, so "bücher.example" and its punycode spelling are
// the same host.
func asciiHost(u *url.URL) string {
	host := u.Hostname()
	if ascii, err := idna.Lookup.ToASCII(host); err == nil {
		return ascii
	}

	return host
}

func isHostOrSubdomain(host, of string) bool {
	return host == of || strings.HasSuffix(host, "."+of)
}

func hasParameters(have, want url.Values) bool {
	for name, values := range want {
		for _, value := range values {
			found := slices.Contains(have[name], value)
			if value == "" {
				found = have.Has(name)
			}
			if !found {
				return false
			}
		}
	}

	return true
}
