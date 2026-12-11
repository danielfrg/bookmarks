// Package fetch is the server's HTTP client for pages it is asked to look at. Every address it
// connects to must be public: a bookmark's URL comes from outside and must not reach the server's
// own network.
package fetch

import (
	"context"
	"errors"
	"io"
	"math"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strconv"
	"strings"
	"syscall"
	"time"

	"go.laravel.com/httpclient"
)

// A current desktop Chrome user agent.
const userAgent = "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 " +
	"(KHTML, like Gecko) Chrome/141.0.0.0 Safari/537.36"

const (
	maxRedirects   = 10
	timeout        = 30 * time.Second
	connectTimeout = 10 * time.Second
)

// ErrBlockedAddress is the error of a fetch that would connect to an address that is not public.
var ErrBlockedAddress = errors.New("the address is not allowed")

type Fetcher struct {
	http         *httpclient.Client
	allowPrivate bool
}

type Fetched struct {
	// After redirects.
	FinalURL    string
	ContentType string
	Status      int
	Body        []byte
	// The body was longer than asked for and was cut.
	Truncated bool
}

func (f *Fetched) IsSuccess() bool {
	return f.Status >= 200 && f.Status <= 299
}

// MediaType is the lower-case media type, without parameters.
func (f *Fetched) MediaType() string {
	mediaType, _, _ := strings.Cut(f.ContentType, ";")

	return strings.ToLower(strings.TrimSpace(mediaType))
}

func New(allowPrivate bool) *Fetcher {
	return &Fetcher{
		http: httpclient.Transport(transport(allowPrivate)).
			CheckRedirect(redirects(allowPrivate)).
			Timeout(timeout).
			UserAgent(userAgent).
			Accept("*/*"),
		allowPrivate: allowPrivate,
	}
}

// Get fetches rawURL (http or https) and keeps at most maxBytes of the body. A status outside
// 2xx is returned, not treated as an error.
func (f *Fetcher) Get(ctx context.Context, rawURL string, maxBytes int) (*Fetched, error) {
	parsed, err := url.Parse(rawURL)
	if err != nil {
		return nil, errors.New("the URL is not valid")
	}
	if parsed.Scheme != "http" && parsed.Scheme != "https" {
		return nil, errors.New("the URL scheme is not supported")
	}
	if !f.allowPrivate && !hostIsPublic(parsed) {
		return nil, ErrBlockedAddress
	}

	// The client's timeout is the longest wait for each part of a streamed body; this one bounds
	// the whole fetch.
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	response, err := f.http.Stream(ctx, http.MethodGet, rawURL)
	if err != nil {
		return nil, err
	}
	defer response.Body.Close()

	// One byte more than asked for tells a cut body from a whole one, without reading the rest.
	body, err := io.ReadAll(io.LimitReader(response.Body, int64(maxBytes)+1))
	if err != nil {
		return nil, err
	}
	truncated := len(body) > maxBytes

	fetched := &Fetched{
		FinalURL:    rawURL,
		ContentType: response.Header.Get("Content-Type"),
		Status:      response.StatusCode,
		Body:        body[:min(len(body), maxBytes)],
		Truncated:   truncated,
	}
	if response.Request != nil {
		fetched.FinalURL = response.Request.URL.String()
	}

	return fetched, nil
}

func transport(allowPrivate bool) *http.Transport {
	dialer := &net.Dialer{Timeout: connectTimeout, KeepAlive: 30 * time.Second}
	if !allowPrivate {
		dialer.Control = refusePrivate
	}

	transport := http.DefaultTransport.(*http.Transport).Clone()
	// A proxy would hide the address being connected to from the checks made here.
	transport.Proxy = nil
	transport.DialContext = dialer.DialContext

	return transport
}

// refusePrivate runs for each address a name resolved to, just before connecting to it, so a
// name that points inside the network cannot be connected to.
func refusePrivate(_, address string, _ syscall.RawConn) error {
	resolved, err := netip.ParseAddrPort(address)
	if err != nil || !IsPublic(resolved.Addr()) {
		return ErrBlockedAddress
	}

	return nil
}

func redirects(allowPrivate bool) func(req *http.Request, via []*http.Request) error {
	return func(req *http.Request, via []*http.Request) error {
		if len(via) >= maxRedirects {
			return errors.New("too many redirects")
		}
		if req.URL.Scheme != "http" && req.URL.Scheme != "https" {
			return errors.New("redirect to an unsupported scheme")
		}
		if !allowPrivate && !hostIsPublic(req.URL) {
			return ErrBlockedAddress
		}

		return nil
	}
}

// hostIsPublic checks an address written in the URL; names are checked when they are connected to.
func hostIsPublic(u *url.URL) bool {
	host := u.Hostname()
	if host == "" {
		return false
	}
	if address, err := netip.ParseAddr(host); err == nil {
		return IsPublic(address)
	}
	// Browsers and resolvers also read 2130706433, 0x7f.1 and 0177.0.0.1 as IPv4 addresses.
	if address, numeric := legacyIPv4(host); numeric {
		return address.IsValid() && IsPublic(address)
	}

	return !strings.EqualFold(host, "localhost")
}

// legacyIPv4 reads host the way inet_aton does: one to four numbers, each decimal, octal (0) or
// hexadecimal (0x), the last one filling the remaining bytes. numeric reports whether host is
// such a form at all (its last part is a number); the address is invalid when it does not fit.
func legacyIPv4(host string) (address netip.Addr, numeric bool) {
	parts := strings.Split(strings.TrimSuffix(host, "."), ".")
	if _, ok := legacyNumber(parts[len(parts)-1]); !ok {
		return netip.Addr{}, false
	}
	if len(parts) > 4 {
		return netip.Addr{}, true
	}

	var value uint64
	for i, part := range parts {
		number, ok := legacyNumber(part)
		last := i == len(parts)-1
		switch {
		case !ok, !last && number > 255:
			return netip.Addr{}, true
		case last:
			if number >= uint64(1)<<(8*(4-i)) {
				return netip.Addr{}, true
			}
			value |= number
		default:
			value |= number << (8 * (3 - i))
		}
	}

	return netip.AddrFrom4([4]byte{byte(value >> 24), byte(value >> 16), byte(value >> 8), byte(value)}), true
}

// legacyNumber reads one part of such an address. A number too large to hold still counts as
// one, so the host is refused rather than read as a name.
func legacyNumber(part string) (uint64, bool) {
	base := 10
	switch {
	case strings.HasPrefix(part, "0x"), strings.HasPrefix(part, "0X"):
		part, base = part[2:], 16
		if part == "" {
			return 0, true
		}
	case len(part) > 1 && part[0] == '0':
		part, base = part[1:], 8
	}

	number, err := strconv.ParseUint(part, base, 64)
	if errors.Is(err, strconv.ErrRange) {
		return math.MaxUint64, true
	}

	return number, err == nil
}

// IsPublic reports whether address is a globally routable unicast address.
func IsPublic(address netip.Addr) bool {
	address = address.Unmap()
	if !address.IsValid() {
		return false
	}
	if address.Is4() {
		return isPublicV4(address.As4())
	}

	return isPublicV6(address)
}

func isPublicV4(octets [4]byte) bool {
	a, b, c := octets[0], octets[1], octets[2]

	return !(a == 0 ||
		a == 10 ||
		a == 127 ||
		(a == 100 && b >= 64 && b <= 127) ||
		(a == 169 && b == 254) ||
		(a == 172 && b >= 16 && b <= 31) ||
		(a == 192 && b == 168) ||
		(a == 192 && b == 0 && c == 0) ||
		(a == 198 && b >= 18 && b <= 19) ||
		a >= 224)
}

func isPublicV6(address netip.Addr) bool {
	bytes := address.As16()
	segment := func(i int) uint16 { return uint16(bytes[2*i])<<8 | uint16(bytes[2*i+1]) }
	first := segment(0)

	return !(address.IsUnspecified() ||
		address.IsLoopback() ||
		first&0xfe00 == 0xfc00 ||
		first&0xffc0 == 0xfe80 ||
		first&0xff00 == 0xff00 ||
		(first == 0x0064 && segment(1) == 0xff9b && segment(2) == 0 && segment(3) == 0 && segment(4) == 0 && segment(5) == 0) ||
		first == 0x2002 ||
		(first == 0x2001 && segment(1) == 0))
}
