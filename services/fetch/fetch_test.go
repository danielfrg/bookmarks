package fetch

import (
	"errors"
	"net"
	"net/netip"
	"net/url"
	"testing"
)

func TestOnlyGloballyRoutableAddressesArePublic(t *testing.T) {
	private := []string{
		"0.0.0.0",
		"10.1.2.3",
		"100.64.0.1",
		"127.0.0.1",
		"169.254.169.254",
		"172.16.0.1",
		"172.31.255.255",
		"192.168.1.1",
		"192.0.0.1",
		"198.18.0.1",
		"224.0.0.1",
		"255.255.255.255",
		"::",
		"::1",
		"fc00::1",
		"fd12:3456::1",
		"fe80::1",
		"ff02::1",
		"::ffff:127.0.0.1",
		"::ffff:10.0.0.1",
		"64:ff9b::a00:1",
		"2002:a00:1::",
		"2001:0:1::",
	}
	for _, address := range private {
		if IsPublic(netip.MustParseAddr(address)) {
			t.Errorf("%s must not be public", address)
		}
	}

	public := []string{
		"93.184.215.14",
		"8.8.8.8",
		"172.32.0.1",
		"100.128.0.1",
		"198.20.0.1",
		"2606:4700:4700::1111",
		"::ffff:8.8.8.8",
	}
	for _, address := range public {
		if !IsPublic(netip.MustParseAddr(address)) {
			t.Errorf("%s must be public", address)
		}
	}
}

func TestAddressesWrittenAsNumbersAreRead(t *testing.T) {
	private := []string{
		"http://2130706433/",
		"http://0x7f000001/",
		"http://0x7f.1/",
		"http://127.1/",
		"http://0177.0.0.1/",
		"http://10.0.258/",
		"http://127.0.0.1./",
		"http://1.2.3.4.5/",
		"http://256.1.1.1/",
		"http://99999999999999999999/",
		"http://0x/",
		"http:///path",
	}
	for _, raw := range private {
		if hostIsPublic(parse(t, raw)) {
			t.Errorf("%s must not be public", raw)
		}
	}

	public := []string{
		"http://134744072/",
		"http://8.8.8.8/",
		"http://0x8.8.2056/",
		"http://example.com/",
		"http://1.example.com/",
		"http://example.com./",
	}
	for _, raw := range public {
		if !hostIsPublic(parse(t, raw)) {
			t.Errorf("%s must be public", raw)
		}
	}
}

func TestANameThatResolvesInsideTheNetworkIsNotConnectedTo(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	_, port, _ := net.SplitHostPort(listener.Addr().String())

	// The name passes the check of the URL; what it resolves to is checked when connecting.
	_, err = transport(false).DialContext(t.Context(), "tcp", net.JoinHostPort("localhost", port))
	if !errors.Is(err, ErrBlockedAddress) {
		t.Errorf("the connection was not refused: %v", err)
	}

	connection, err := transport(true).DialContext(t.Context(), "tcp", net.JoinHostPort("localhost", port))
	if err != nil {
		t.Fatalf("private addresses were allowed: %v", err)
	}
	connection.Close()
}

func parse(t *testing.T, raw string) *url.URL {
	t.Helper()
	parsed, err := url.Parse(raw)
	if err != nil {
		t.Fatal(err)
	}

	return parsed
}
