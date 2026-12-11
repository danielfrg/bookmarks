// Package urls validates bookmark URLs and normalizes them for duplicate detection.
package urls

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
)

// MaxLength is the longest accepted URL, in bytes.
const MaxLength = 2048

// IsValid reports whether a bookmark can have this URL: http or https, with a host, and not
// over-long.
func IsValid(raw string) bool {
	trimmed := strings.TrimSpace(raw)

	return len(trimmed) <= MaxLength && isWebURL(trimmed)
}

// Normalize normalizes a URL for duplicate detection: lower-case scheme and host, keep userinfo
// and an explicit port, strip trailing slashes from the path, sort query pairs by (key, value) and
// re-encode them, keep the fragment. Input that cannot be parsed is returned trimmed.
//
// The rules mirror Python's urllib.parse, which is what existing bookmarks were de-duplicated with.
func Normalize(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return ""
	}

	parts := split(trimmed)

	netloc := strings.ToLower(parts.hostname)
	if parts.port != "" {
		port, err := strconv.ParseInt(parts.port, 10, 64)
		switch {
		case err != nil || port < 0 || port > 65535:
			return trimmed
		case port != 0:
			netloc += fmt.Sprintf(":%d", port)
		}
	}
	if auth := authority(parts.userinfo); auth != "" {
		netloc = auth + "@" + netloc
	}

	out := strings.TrimRight(parts.path, "/")
	if parts.params != "" {
		out += ";" + parts.params
	}
	schemeUsesNetloc := parts.scheme != "" && slices.Contains(usesNetloc, parts.scheme)
	if netloc != "" || (schemeUsesNetloc && !strings.HasPrefix(out, "//")) {
		if out != "" && !strings.HasPrefix(out, "/") {
			out = "/" + out
		}
		out = "//" + netloc + out
	}
	if parts.scheme != "" {
		out = parts.scheme + ":" + out
	}
	if query := sortedQuery(parts.query); query != "" {
		out += "?" + query
	}
	if parts.fragment != "" {
		out += "#" + parts.fragment
	}

	return out
}

// Schemes for which Python's urlunparse always emits "//", even with an empty netloc.
var usesNetloc = []string{
	"ftp", "http", "gopher", "nntp", "telnet", "imap", "wais", "file", "mms", "https", "shttp", "snews", "prospero",
	"rtsp", "rtspu", "rsync", "svn", "svn+ssh", "sftp", "nfs", "git", "git+ssh", "ws", "wss",
}

// parts are the raw (not percent-decoded) components of a URL, as Python's urlparse splits them.
type parts struct {
	scheme   string
	userinfo string
	hostname string
	port     string
	path     string
	params   string
	query    string
	fragment string
}

func split(url string) parts {
	var parts parts
	rest := removeTabsAndNewlines(url)

	if colon := strings.Index(rest, ":"); colon > 0 && isScheme(rest[:colon]) {
		parts.scheme = strings.ToLower(rest[:colon])
		rest = rest[colon+1:]
	}

	netloc := ""
	if afterSlashes, ok := strings.CutPrefix(rest, "//"); ok {
		end := strings.IndexAny(afterSlashes, "/?#")
		if end < 0 {
			end = len(afterSlashes)
		}
		netloc, rest = afterSlashes[:end], afterSlashes[end:]
	}

	rest, parts.fragment, _ = strings.Cut(rest, "#")
	rest, parts.query, _ = strings.Cut(rest, "?")
	lastSegment := strings.LastIndex(rest, "/") + 1
	if semicolon := strings.Index(rest[lastSegment:], ";"); semicolon >= 0 {
		parts.params = rest[lastSegment+semicolon+1:]
		rest = rest[:lastSegment+semicolon]
	}
	parts.path = rest

	host := netloc
	if at := strings.LastIndex(netloc, "@"); at >= 0 {
		parts.userinfo = netloc[:at]
		host = netloc[at+1:]
	}
	if strings.HasPrefix(host, "[") {
		if bracket := strings.Index(host, "]"); bracket >= 0 {
			parts.hostname = host[:bracket+1]
			parts.port, _ = strings.CutPrefix(host[bracket+1:], ":")

			return parts
		}
	}
	if colon := strings.LastIndex(host, ":"); colon >= 0 {
		parts.port = host[colon+1:]
		host = host[:colon]
	}
	parts.hostname = host

	return parts
}

func removeTabsAndNewlines(text string) string {
	return strings.NewReplacer("\t", "", "\r", "", "\n", "").Replace(text)
}

func isScheme(candidate string) bool {
	if candidate == "" {
		return false
	}
	for index, c := range []byte(candidate) {
		if isASCIILetter(c) {
			continue
		}
		if index == 0 || !(isASCIIDigit(c) || c == '+' || c == '-' || c == '.') {
			return false
		}
	}

	return true
}

func authority(userinfo string) string {
	user, password, _ := strings.Cut(userinfo, ":")
	if user == "" {
		return ""
	}
	if password == "" {
		return user
	}

	return user + ":" + password
}

func sortedQuery(query string) string {
	var pairs [][2]string
	for piece := range strings.SplitSeq(query, "&") {
		if piece == "" {
			continue
		}
		key, value, _ := strings.Cut(piece, "=")
		pairs = append(pairs, [2]string{unquotePlus(key), unquotePlus(value)})
	}
	slices.SortFunc(pairs, func(a, b [2]string) int {
		if byKey := strings.Compare(a[0], b[0]); byKey != 0 {
			return byKey
		}

		return strings.Compare(a[1], b[1])
	})

	encoded := make([]string, len(pairs))
	for index, pair := range pairs {
		encoded[index] = quote(pair[0]) + "=" + quote(pair[1])
	}

	return strings.Join(encoded, "&")
}

// unquotePlus mirrors urllib.parse.unquote_plus: "+" is a space, "%XX" is a byte, invalid UTF-8
// becomes U+FFFD.
func unquotePlus(encoded string) string {
	spaced := strings.ReplaceAll(encoded, "+", " ")
	if !strings.Contains(spaced, "%") {
		return spaced
	}

	decoded := make([]byte, 0, len(spaced))
	for index := 0; index < len(spaced); {
		if spaced[index] == '%' && index+2 < len(spaced) {
			if b, ok := hexByte(spaced[index+1], spaced[index+2]); ok {
				decoded = append(decoded, b)
				index += 3
				continue
			}
		}
		decoded = append(decoded, spaced[index])
		index++
	}

	return strings.ToValidUTF8(string(decoded), "�")
}

func hexByte(high, low byte) (byte, bool) {
	h, ok := hexDigit(high)
	if !ok {
		return 0, false
	}
	l, ok := hexDigit(low)
	if !ok {
		return 0, false
	}

	return h<<4 | l, true
}

func hexDigit(c byte) (byte, bool) {
	switch {
	case isASCIIDigit(c):
		return c - '0', true
	case c >= 'a' && c <= 'f':
		return c - 'a' + 10, true
	case c >= 'A' && c <= 'F':
		return c - 'A' + 10, true
	default:
		return 0, false
	}
}

// quote mirrors urllib.parse.quote(s, safe="").
func quote(text string) string {
	var quoted strings.Builder
	for _, b := range []byte(text) {
		if isASCIILetter(b) || isASCIIDigit(b) || b == '_' || b == '.' || b == '-' || b == '~' {
			quoted.WriteByte(b)
		} else {
			fmt.Fprintf(&quoted, "%%%02X", b)
		}
	}

	return quoted.String()
}

func isASCIILetter(c byte) bool {
	return (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z')
}

func isASCIIDigit(c byte) bool {
	return c >= '0' && c <= '9'
}
