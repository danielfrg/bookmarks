package urls

import (
	"math"
	"net/netip"
	"strconv"
	"strings"

	"golang.org/x/net/idna"
)

// Host names are checked the way browsers do (the URL standard): UTS #46 lookup processing
// without the STD3, hyphen and DNS length restrictions.
var hostProfile = idna.New(
	idna.MapForLookup(),
	idna.Transitional(false),
	idna.BidiRule(),
	idna.CheckJoiners(true),
	idna.CheckHyphens(false),
	idna.StrictDomainName(false),
	idna.VerifyDNSLength(false),
)

// isWebURL reports whether a browser would accept the text as an absolute http or https URL
// with a host.
func isWebURL(text string) bool {
	text = strings.TrimFunc(text, func(c rune) bool { return c <= ' ' })
	text = removeTabsAndNewlines(text)

	scheme, rest, found := strings.Cut(text, ":")
	if !found || !isScheme(scheme) {
		return false
	}
	if scheme = strings.ToLower(scheme); scheme != "http" && scheme != "https" {
		return false
	}

	// Browsers accept any number of slashes, of either kind, before the host.
	rest = strings.TrimLeft(rest, `/\`)
	if end := strings.IndexAny(rest, `/\?#`); end >= 0 {
		rest = rest[:end]
	}
	if at := strings.LastIndex(rest, "@"); at >= 0 {
		rest = rest[at+1:]
	}

	host, port := splitHostPort(rest)

	return isPort(port) && isHost(host)
}

// splitHostPort splits at the first colon outside the brackets of an IPv6 address.
func splitHostPort(authority string) (host, port string) {
	inBrackets := false
	for index, c := range []byte(authority) {
		switch c {
		case '[':
			inBrackets = true
		case ']':
			inBrackets = false
		case ':':
			if !inBrackets {
				return authority[:index], authority[index+1:]
			}
		}
	}

	return authority, ""
}

func isPort(port string) bool {
	if port == "" {
		return true
	}
	for _, c := range []byte(port) {
		if !isASCIIDigit(c) {
			return false
		}
	}
	number, err := strconv.ParseUint(port, 10, 16)

	return err == nil && number <= math.MaxUint16
}

func isHost(host string) bool {
	if host == "" {
		return false
	}
	if strings.HasPrefix(host, "[") {
		return strings.HasSuffix(host, "]") && isIPv6(host[1:len(host)-1])
	}

	domain, err := hostProfile.ToASCII(strings.ToValidUTF8(percentDecode(host), "�"))
	if err != nil || domain == "" || strings.ContainsFunc(domain, isForbiddenInDomain) {
		return false
	}

	return !endsInNumber(domain) || isIPv4(domain)
}

func percentDecode(text string) string {
	if !strings.Contains(text, "%") {
		return text
	}

	decoded := make([]byte, 0, len(text))
	for index := 0; index < len(text); {
		if text[index] == '%' && index+2 < len(text) {
			if b, ok := hexByte(text[index+1], text[index+2]); ok {
				decoded = append(decoded, b)
				index += 3
				continue
			}
		}
		decoded = append(decoded, text[index])
		index++
	}

	return string(decoded)
}

func isForbiddenInDomain(c rune) bool {
	return c <= ' ' || c == 0x7F || strings.ContainsRune(`#%/:<>?@[\]^|`, c)
}

func isIPv6(text string) bool {
	if strings.Contains(text, "%") {
		return false
	}
	address, err := netip.ParseAddr(text)

	return err == nil && address.Is6()
}

// endsInNumber reports whether the last label of a host is a number, which makes the whole
// host an IPv4 address (and nothing else) for a browser.
func endsInNumber(host string) bool {
	labels := strings.Split(host, ".")
	if labels[len(labels)-1] == "" {
		if len(labels) == 1 {
			return false
		}
		labels = labels[:len(labels)-1]
	}
	last := labels[len(labels)-1]
	if last == "" {
		return false
	}
	if strings.Trim(last, "0123456789") == "" {
		return true
	}
	_, ok := ipv4Number(last)

	return ok
}

// isIPv4 accepts what browsers do: one to four parts in decimal, octal (leading 0) or
// hexadecimal (leading 0x), where the last part fills the remaining bytes.
func isIPv4(host string) bool {
	labels := strings.Split(host, ".")
	if labels[len(labels)-1] == "" && len(labels) > 1 {
		labels = labels[:len(labels)-1]
	}
	if len(labels) > 4 {
		return false
	}

	for index, label := range labels {
		number, ok := ipv4Number(label)
		if !ok {
			return false
		}
		limit := uint64(256)
		if index == len(labels)-1 {
			limit = 1 << (8 * (5 - len(labels)))
		}
		if number >= limit {
			return false
		}
	}

	return true
}

func ipv4Number(label string) (uint64, bool) {
	if label == "" {
		return 0, false
	}

	base := 10
	switch {
	case hasHexPrefix(label):
		label, base = label[2:], 16
	case len(label) > 1 && label[0] == '0':
		label, base = label[1:], 8
	}
	if label == "" {
		return 0, true
	}
	if strings.ContainsAny(label, "+-_") {
		return 0, false
	}
	number, err := strconv.ParseUint(label, base, 64)
	if err != nil {
		// Too large for an address, whatever its exact value.
		return math.MaxUint64, isNumberOverflow(err)
	}

	return number, true
}

func hasHexPrefix(label string) bool {
	return strings.HasPrefix(label, "0x") || strings.HasPrefix(label, "0X")
}

func isNumberOverflow(err error) bool {
	numError, ok := err.(*strconv.NumError)

	return ok && numError.Err == strconv.ErrRange
}
