package feature_test

import (
	"bytes"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"go.laravel.com/httpclienttest"

	"app/services"
	"app/services/fetch"
	"app/services/metadata"
	"app/tests"
)

func TestAddressesInsideTheNetworkAreRefused(t *testing.T) {
	client := tests.New(t)
	sent := httpclienttest.New(client)
	fetcher := fetch.New(false)

	for _, url := range []string{
		"http://127.0.0.1/",
		"http://127.0.0.1:8080/admin",
		"http://10.0.0.5/",
		"http://192.168.1.1/router",
		"http://169.254.169.254/latest/meta-data/",
		"http://[::1]/",
		"http://[fd00::1]/",
		"http://localhost/",
		"http://LOCALHOST:3000/",
		"http://0.0.0.0/",
		"http://2130706433/",
	} {
		if _, err := fetcher.Get(client.Context(), url, 1024); !errors.Is(err, fetch.ErrBlockedAddress) {
			t.Errorf("%s: %v", url, err)
		}
	}
	for _, url := range []string{
		"ftp://example.com/file",
		"file:///etc/passwd",
		"javascript:alert(1)",
		"not a url",
	} {
		if _, err := fetcher.Get(client.Context(), url, 1024); err == nil {
			t.Errorf("%s was fetched", url)
		}
	}

	sent.AssertNothingSent()
}

func TestARedirectInsideTheNetworkIsRefused(t *testing.T) {
	client := tests.New(t)
	sent := httpclienttest.New(client).
		Respond("example.com/inside", httpclienttest.Status(302).WithHeader("Location", "http://192.168.1.1/router")).
		Respond("example.com/file", httpclienttest.Status(302).WithHeader("Location", "ftp://example.com/file")).
		Respond("example.com/moved", httpclienttest.Status(301).WithHeader("Location", "/here")).
		Respond("example.com/here", httpclienttest.Text("here")).
		Respond("example.com/loop", httpclienttest.Status(302).WithHeader("Location", "/loop"))
	fetcher := services.From(client.Context()).Fetcher

	if _, err := fetcher.Get(client.Context(), "https://example.com/inside", 1024); !errors.Is(err, fetch.ErrBlockedAddress) {
		t.Errorf("the redirect was followed: %v", err)
	}
	if _, err := fetcher.Get(client.Context(), "https://example.com/file", 1024); err == nil {
		t.Error("a redirect to another scheme was followed")
	}
	if _, err := fetcher.Get(client.Context(), "https://example.com/loop", 1024); err == nil {
		t.Error("redirects were followed without end")
	}

	moved, err := fetcher.Get(client.Context(), "https://example.com/moved", 1024)
	if err != nil {
		t.Fatal(err)
	}
	if moved.FinalURL != "https://example.com/here" || string(moved.Body) != "here" {
		t.Errorf("got %q from %s", moved.Body, moved.FinalURL)
	}

	sent.AssertNotSent(func(req *httpclienttest.Request) bool {
		return req.URL == "http://192.168.1.1/router" || req.URL == "ftp://example.com/file"
	})
	if loops := countSent(sent, "https://example.com/loop"); loops != 10 {
		t.Errorf("the loop was requested %d times", loops)
	}
}

func TestPrivateAddressesCanBeAllowedForDevelopment(t *testing.T) {
	client := tests.New(t)
	httpclienttest.New(client).Respond("127.0.0.1*", httpclienttest.Text("local"))

	fetched, err := fetch.New(true).Get(client.Context(), "http://127.0.0.1:8080/", 1024)
	if err != nil {
		t.Fatal(err)
	}

	if string(fetched.Body) != "local" {
		t.Errorf("got %q", fetched.Body)
	}
}

func TestAFetchReportsStatusTypeAndTruncation(t *testing.T) {
	client := tests.New(t)
	sent := httpclienttest.New(client).
		Respond("example.com/page", httpclienttest.Text("0123456789").WithHeader("Content-Type", "Text/HTML; charset=UTF-8")).
		Respond("example.com/missing", httpclienttest.Status(404))
	fetcher := fetch.New(false)

	page, err := fetcher.Get(client.Context(), "https://example.com/page", 4)
	if err != nil {
		t.Fatal(err)
	}
	if !page.IsSuccess() || page.MediaType() != "text/html" || string(page.Body) != "0123" || !page.Truncated {
		t.Errorf("got %+v", page)
	}

	whole, err := fetcher.Get(client.Context(), "https://example.com/page", 10)
	if err != nil {
		t.Fatal(err)
	}
	if whole.Truncated || string(whole.Body) != "0123456789" {
		t.Errorf("got %+v", whole)
	}

	missing, err := fetcher.Get(client.Context(), "https://example.com/missing", 10)
	if err != nil {
		t.Fatal(err)
	}
	if missing.Status != 404 || missing.IsSuccess() {
		t.Errorf("got %+v", missing)
	}

	sent.AssertSent(func(req *httpclienttest.Request) bool {
		return req.HasHeader("Accept", "*/*") && req.HasHeader("User-Agent",
			"Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/141.0.0.0 Safari/537.36")
	})
}

func TestMetadataIsReadFromAFetchedPage(t *testing.T) {
	client := tests.New(t)
	httpclienttest.New(client).
		Respond("example.com/blog/post", httpclienttest.Text(`<head><title>A post</title><meta property="og:image" content="cover.png"></head>`)).
		Respond("example.com/gone", httpclienttest.Status(410))
	fetcher := services.From(client.Context()).Fetcher

	found, err := metadata.Fetch(client.Context(), fetcher, "https://example.com/blog/post")
	if err != nil {
		t.Fatal(err)
	}
	want := metadata.Metadata{Title: "A post", PreviewImageURL: "https://example.com/blog/cover.png"}
	if found != want {
		t.Errorf("got %+v, want %+v", found, want)
	}

	if _, err := metadata.Fetch(client.Context(), fetcher, "https://example.com/gone"); err == nil || err.Error() != "the page answered with status 410" {
		t.Errorf("got %v", err)
	}
}

func countSent(sent *httpclienttest.Fake, url string) int {
	count := 0
	for _, req := range sent.Sent() {
		if req.URL == url {
			count++
		}
	}

	return count
}

func TestABodyIsReadOnlyAsFarAsAskedFor(t *testing.T) {
	client := tests.New(t)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/moved" {
			http.Redirect(w, r, "/page", http.StatusFound)
			return
		}
		w.Header().Set("Content-Type", "text/plain")
		w.Write(bytes.Repeat([]byte("0123456789"), 100_000))
	}))
	t.Cleanup(server.Close)
	httpclienttest.New(client).AllowStrayRequests(server.URL + "/*")

	page, err := fetch.New(true).Get(client.Context(), server.URL+"/moved", 25)
	if err != nil {
		t.Fatal(err)
	}
	if string(page.Body) != "0123456789012345678901234" || !page.Truncated || page.FinalURL != server.URL+"/page" {
		t.Errorf("got %+v", page)
	}

	if _, err := fetch.New(false).Get(client.Context(), server.URL+"/page", 25); !errors.Is(err, fetch.ErrBlockedAddress) {
		t.Errorf("a local server was fetched: %v", err)
	}
}
