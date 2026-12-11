package urls_test

import (
	"strings"
	"testing"

	"app/support/urls"
)

type normalizeCase struct{ input, expected string }

func checkNormalize(t *testing.T, cases []normalizeCase) {
	t.Helper()

	for _, c := range cases {
		if got := urls.Normalize(c.input); got != c.expected {
			t.Errorf("Normalize(%q) = %q, want %q", c.input, got, c.expected)
		}
	}
}

func TestNormalizeMatchesTheReferenceCases(t *testing.T) {
	checkNormalize(t, []normalizeCase{
		{"HTTPS://Example.COM/a/?b=2&a=1", "https://example.com/a?a=1&b=2"},
		{"https://example.com/", "https://example.com"},
		{"https://x.com/p#s", "https://x.com/p#s"},
		{"http://x.com:8080/", "http://x.com:8080"},
		// trailing slash handling
		{"https://example.com/path/", "https://example.com/path"},
		{"https://example.com/path/to/page/", "https://example.com/path/to/page"},
		{"https://example.com/path", "https://example.com/path"},
		// query parameters
		{"https://example.com?z=1&a=2", "https://example.com?a=2&z=1"},
		{"https://example.com?c=3&b=2&a=1", "https://example.com?a=1&b=2&c=3"},
		{"https://example.com?param=value", "https://example.com?param=value"},
		{"https://example.com?", "https://example.com"},
		{"https://example.com?empty=&filled=value", "https://example.com?empty=&filled=value"},
		{"https://example.com?z=1&a=2&z=3&b=4", "https://example.com?a=2&b=4&z=1&z=3"},
		{"https://example.com?param=value1&param=value2", "https://example.com?param=value1&param=value2"},
		{"https://example.com?special=%21%40%23%24%25", "https://example.com?special=%21%40%23%24%25"},
		{"https://example.com?a=b+c", "https://example.com?a=b%20c"},
		{"https://example.com?flag&a=1", "https://example.com?a=1&flag="},
		// case sensitivity
		{"https://EXAMPLE.com/Path/To/Page", "https://example.com/Path/To/Page"},
		{"https://EXAMPLE.COM/API/v1/Users", "https://example.com/API/v1/Users"},
		{"HTTPS://EXAMPLE.COM/path", "https://example.com/path"},
		// encoding
		{"https://example.com/path%20with%20spaces", "https://example.com/path%20with%20spaces"},
		{"https://example.com/caf%C3%A9", "https://example.com/caf%C3%A9"},
		{"https://example.com/path?q=hello%20world", "https://example.com/path?q=hello%20world"},
		{"https://example.com/pàth", "https://example.com/pàth"},
		// protocols
		{"FTP://example.com", "ftp://example.com"},
		{"HTTP://EXAMPLE.COM", "http://example.com"},
		{"https://example.com", "https://example.com"},
		{"file:///path/to/file", "file:///path/to/file"},
		// ports
		{"https://example.com:8080", "https://example.com:8080"},
		{"https://EXAMPLE.COM:8080", "https://example.com:8080"},
		{"http://example.com:80", "http://example.com:80"},
		{"https://example.com:443", "https://example.com:443"},
		// userinfo
		{"https://user:pass@EXAMPLE.COM", "https://user:pass@example.com"},
		{"https://user@EXAMPLE.COM", "https://user@example.com"},
		{"ftp://admin:secret@EXAMPLE.COM", "ftp://admin:secret@example.com"},
		// fragments
		{"https://example.com#", "https://example.com"},
		{"https://example.com#section", "https://example.com#section"},
		{"https://EXAMPLE.COM/path#Section", "https://example.com/path#Section"},
		{"https://EXAMPLE.COM/path/#Section", "https://example.com/path#Section"},
		{"https://example.com?a=1#fragment", "https://example.com?a=1#fragment"},
		{"https://example.com?z=2&a=1#fragment", "https://example.com?a=1&z=2#fragment"},
		// edge cases
		{"", ""},
		{"   ", ""},
		{"   https://example.com   ", "https://example.com"},
		{"not-a-url", "not-a-url"},
		{"://invalid", "://invalid"},
		// IDN
		{"https://xn--fsq.xn--0zwm56d", "https://xn--fsq.xn--0zwm56d"},
		{"https://测试.中国", "https://测试.中国"},
	})
}

func TestNormalizeHandlesPortsBracketsAndBadEscapes(t *testing.T) {
	checkNormalize(t, []normalizeCase{
		{"https://example.com:abc/x/", "https://example.com:abc/x/"},
		{"https://example.com:99999/", "https://example.com:99999/"},
		{"http://example.com:0/", "http://example.com"},
		{"http://example.com:/a", "http://example.com/a"},
		{"https://[::1]:8080/A/", "https://[::1]:8080/A"},
		{"https://:secret@Example.com/", "https://example.com"},
		{"https://user:@Example.com/", "https://user@example.com"},
		{"https://user:p!ss@example.com/x/", "https://user:p!ss@example.com/x"},
		{"https://example.com/a;p=1?x=1", "https://example.com/a;p=1?x=1"},
		{"https://example.com/;p=1", "https://example.com/;p=1"},
		{"https://example.com/a/;p=1", "https://example.com/a;p=1"},
		{"https://example.com?b=1;c&a=2", "https://example.com?a=2&b=1%3Bc"},
		{"https://example.com?a=%FF%FE", "https://example.com?a=%FF%FE"},
		{"https://example.com?b=1&a=100%", "https://example.com?b=1&a=100%"},
		{"https://example.com/100%/", "https://example.com/100%/"},
		{"https://exa\tmple.com/", "https://exa\tmple.com/"},
		{"HTTPS://Example.com/\n", "https://example.com"},
	})
}

func TestOnlyWebURLsWithAHostAreValid(t *testing.T) {
	valid := []string{
		"https://example.com",
		"http://example.com/path?q=1#top",
		"  HTTPS://Example.COM:8443/  ",
		"https://user:pass@example.com/",
		"https://example.com:/",
		"https://测试.example",
		"https://xn--fsq.example",
		"https://192.0.2.1/",
		"https://[2001:db8::1]:8080/",
		"https://my_host.example.com/",
		"https://example.com./",
		"https://example.com/?q=a|b",
		"https://example.com/{id}/a%20b",
		"https://example.com/100%",
		"https://example.com/" + strings.Repeat("a", urls.MaxLength-len("https://example.com/")),
	}
	for _, url := range valid {
		if !urls.IsValid(url) {
			t.Errorf("IsValid(%q) = false, want true", url)
		}
	}

	invalid := []string{
		"",
		"   ",
		"example.com",
		"not-a-url",
		"://invalid",
		"ftp://example.com",
		"file:///path/to/file",
		"javascript:alert(1)",
		"mailto:someone@example.com",
		"http:example.com",
		`https:\\example.com\path`,
		"https://exa\tmple.com/",
		"https://",
		"https:///",
		"https://user@/",
		"https://:8080/",
		"https://example.com:abc/",
		"https://example.com:99999/",
		"https://exa mple.com/",
		"https://exa%mple.com/",
		"https://[::1/",
		"https://[example]/",
		"https://[fe80::1%25eth0]/",
		"https://192.0.2.256/",
		"https://1.2.3.4.5/",
		"https://example.com/" + strings.Repeat("a", urls.MaxLength),
	}
	for _, url := range invalid {
		if urls.IsValid(url) {
			t.Errorf("IsValid(%q) = true, want false", url)
		}
	}
}
