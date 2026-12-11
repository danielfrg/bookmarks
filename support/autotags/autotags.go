// Package autotags reads auto-tagging rules: one per line, "<url-pattern> <tag> [<tag>...]",
// with "#" comments.
package autotags

import (
	"strings"
	"unicode"

	"golang.org/x/net/idna"
)

// Tags returns the tags of every rule whose pattern matches url, as written (not normalized).
//
// A pattern's host matches itself and its subdomains, its path and fragment are prefixes, and
// each of its query parameters must be in the URL (a parameter without a value matches any
// value). Nothing is case-sensitive.
func Tags(rules, url string) []string {
	tags := []string{}

	_, address, found := strings.Cut(strings.ToLower(url), "://")
	if !found {
		return tags
	}
	target := partsOf(address)
	if target.host == "" {
		return tags
	}

	for line := range strings.SplitSeq(strings.ToLower(rules), "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "#") {
			continue
		}
		words := strings.Fields(withoutComment(line))
		if len(words) < 2 {
			continue
		}

		pattern := words[0]
		if rest, ok := strings.CutPrefix(pattern, "https://"); ok {
			pattern = rest
		} else if rest, ok := strings.CutPrefix(pattern, "http://"); ok {
			pattern = rest
		}
		if partsOf(pattern).matches(target) {
			tags = append(tags, words[1:]...)
		}
	}

	return tags
}

// A comment starts at a "#" that follows whitespace, so "example.com/#section" stays a pattern.
func withoutComment(line string) string {
	afterSpace := false
	for index, c := range line {
		if c == '#' && afterSpace {
			return line[:index]
		}
		afterSpace = unicode.IsSpace(c)
	}

	return line
}

type parts struct {
	host     string
	path     string
	query    string
	fragment string
}

// partsOf splits an address that has no scheme: host[:port][/path][?query][#fragment].
func partsOf(rest string) parts {
	rest, fragment, _ := strings.Cut(rest, "#")
	rest, query, _ := strings.Cut(rest, "?")
	authority, path := rest, ""
	if slash := strings.Index(rest, "/"); slash >= 0 {
		authority, path = rest[:slash], rest[slash:]
	}

	return parts{host: host(authority), path: path, query: query, fragment: fragment}
}

func (p parts) matches(url parts) bool {
	if p.host == "" || (url.host != p.host && !strings.HasSuffix(url.host, "."+p.host)) {
		return false
	}
	if !strings.HasPrefix(url.path, p.path) || !strings.HasPrefix(url.fragment, p.fragment) {
		return false
	}

	have := parameters(url.query)
	for _, want := range parameters(p.query) {
		if !hasParameter(have, want) {
			return false
		}
	}

	return true
}

func hasParameter(have []parameter, want parameter) bool {
	for _, candidate := range have {
		if candidate.name == want.name && (want.value == "" || candidate.value == want.value) {
			return true
		}
	}

	return false
}

var hostProfile = idna.New(
	idna.MapForLookup(),
	idna.Transitional(false),
	idna.BidiRule(),
	idna.CheckJoiners(true),
	idna.CheckHyphens(false),
	idna.StrictDomainName(false),
	idna.VerifyDNSLength(false),
)

// host is the host without user info and port, in its ASCII form so "bücher.example" and its
// punycode spelling are the same host.
func host(authority string) string {
	host := authority
	if at := strings.LastIndex(host, "@"); at >= 0 {
		host = host[at+1:]
	}
	if colon := strings.LastIndex(host, ":"); colon >= 0 && strings.Trim(host[colon+1:], "0123456789") == "" {
		host = host[:colon]
	}

	ascii, err := hostProfile.ToASCII(host)
	if err != nil {
		return host
	}

	return ascii
}

type parameter struct {
	name, value string
}

// parameters reads a query string leniently: a bad percent escape stays as written.
func parameters(query string) []parameter {
	var all []parameter
	for piece := range strings.SplitSeq(query, "&") {
		if piece == "" {
			continue
		}
		name, value, _ := strings.Cut(piece, "=")
		all = append(all, parameter{decode(name), decode(value)})
	}

	return all
}

func decode(encoded string) string {
	spaced := strings.ReplaceAll(encoded, "+", " ")
	if !strings.Contains(spaced, "%") {
		return spaced
	}

	decoded := make([]byte, 0, len(spaced))
	for index := 0; index < len(spaced); {
		if spaced[index] == '%' && index+2 < len(spaced) {
			high, low := hexDigit(spaced[index+1]), hexDigit(spaced[index+2])
			if high >= 0 && low >= 0 {
				decoded = append(decoded, byte(high<<4|low))
				index += 3
				continue
			}
		}
		decoded = append(decoded, spaced[index])
		index++
	}

	return string([]rune(string(decoded)))
}

func hexDigit(c byte) int {
	switch {
	case c >= '0' && c <= '9':
		return int(c - '0')
	case c >= 'a' && c <= 'f':
		return int(c-'a') + 10
	case c >= 'A' && c <= 'F':
		return int(c-'A') + 10
	default:
		return -1
	}
}
