// Package urls validates bookmark URLs and normalizes them for duplicate detection.
package urls

import (
	"net/netip"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

// MaxLength is the longest accepted URL, in characters.
const MaxLength = 2048

// IsValid reports whether a bookmark can have this URL: http or https, with a host, and not
// over-long. Only the authority is parsed, so a path or query that browsers accept and net/url
// refuses ("/100%") does not make a page impossible to bookmark.
func IsValid(raw string) bool {
	trimmed := strings.TrimSpace(raw)
	if utf8.RuneCountInString(trimmed) > MaxLength || strings.ContainsFunc(trimmed, isSpaceOrControl) {
		return false
	}
	scheme, rest, found := strings.Cut(trimmed, "://")
	if !found || !(strings.EqualFold(scheme, "http") || strings.EqualFold(scheme, "https")) {
		return false
	}

	parsed, err := url.Parse("//" + authority(rest))
	if err != nil || parsed.Hostname() == "" {
		return false
	}
	if _, err := strconv.ParseUint(parsed.Port(), 10, 16); err != nil && parsed.Port() != "" {
		return false
	}

	return isHost(parsed.Hostname(), strings.HasPrefix(parsed.Host, "["))
}

func isSpaceOrControl(c rune) bool {
	return unicode.IsSpace(c) || unicode.IsControl(c)
}

// authority is the "user:password@host:port" at the start of what follows "//".
func authority(afterSlashes string) string {
	end := strings.IndexAny(afterSlashes, "/?#")
	if end < 0 {
		return afterSlashes
	}

	return afterSlashes[:end]
}

// isHost refuses what can only be a mistyped address: brackets around something that is not
// IPv6, and a name ending in a number that is not IPv4.
func isHost(host string, bracketed bool) bool {
	address, err := netip.ParseAddr(host)
	if bracketed {
		return err == nil && address.Is6() && address.Zone() == ""
	}
	labels := strings.Split(strings.TrimSuffix(host, "."), ".")
	if last := labels[len(labels)-1]; last != "" && strings.Trim(last, "0123456789") == "" {
		return err == nil && address.Is4()
	}

	return true
}

// Normalize normalizes a URL for duplicate detection: lower-case scheme and host, keep userinfo
// and an explicit port, strip trailing slashes from the path, sort query pairs by (key, value) and
// re-encode them, keep the fragment. Input that is not a URL with a host is returned trimmed.
//
// Existing bookmarks are stored under the result, so it must not change for a URL a bookmark
// can have.
func Normalize(raw string) string {
	trimmed := strings.TrimSpace(raw)
	parsed, err := url.Parse(trimmed)
	if err != nil || parsed.Host == "" {
		return trimmed
	}

	host := strings.TrimSuffix(strings.ToLower(parsed.Host), ":"+parsed.Port())
	if port := parsed.Port(); port != "" {
		number, err := strconv.ParseUint(port, 10, 16)
		if err != nil {
			return trimmed
		}
		if number != 0 {
			host += ":" + strconv.FormatUint(number, 10)
		}
	}
	// net/url re-encodes userinfo; here it stays as written.
	_, afterSlashes, _ := strings.Cut(trimmed, "//")
	if userinfo, _, found := cutLast(authority(afterSlashes), "@"); found {
		user, password, _ := strings.Cut(userinfo, ":")
		if user != "" && password != "" {
			user += ":" + password
		}
		if user != "" {
			host = user + "@" + host
		}
	}

	out := parsed.Scheme + "://" + host + withoutTrailingSlashes(asWritten(parsed.RawPath, parsed.EscapedPath()))
	if query := sortedQuery(parsed.RawQuery); query != "" {
		out += "?" + query
	}
	if fragment := asWritten(parsed.RawFragment, parsed.EscapedFragment()); fragment != "" {
		out += "#" + fragment
	}

	return out
}

func cutLast(text, separator string) (before, after string, found bool) {
	index := strings.LastIndex(text, separator)
	if index < 0 {
		return text, "", false
	}

	return text[:index], text[index+len(separator):], true
}

// asWritten is a path or fragment as it was in the URL, not re-encoded: net/url keeps the
// original spelling only when it differs from its own encoding.
func asWritten(raw, escaped string) string {
	if raw != "" {
		return raw
	}

	return escaped
}

// withoutTrailingSlashes leaves the parameters of the last segment (";...") in place: they are
// not part of the path, so "/a/;p=1" is "/a;p=1".
func withoutTrailingSlashes(path string) string {
	params := ""
	lastSegment := strings.LastIndex(path, "/") + 1
	if semicolon := strings.Index(path[lastSegment:], ";"); semicolon >= 0 {
		path, params = path[:lastSegment+semicolon], path[lastSegment+semicolon:]
	}
	path = strings.TrimRight(path, "/")
	if path == "" && params != "" {
		path = "/"
	}

	return path + params
}

// sortedQuery is left as written when it has an escape that cannot be decoded.
func sortedQuery(query string) string {
	// Only "&" separates pairs here; net/url refuses a ";" that is not escaped.
	values, err := url.ParseQuery(strings.ReplaceAll(query, ";", "%3B"))
	if err != nil {
		return query
	}
	for _, sameKey := range values {
		slices.Sort(sameKey)
	}

	return strings.ReplaceAll(values.Encode(), "+", "%20")
}
