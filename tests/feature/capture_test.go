package feature_test

import (
	"errors"
	"regexp"
	"strings"
	"testing"
	"unicode/utf8"

	"go.laravel.com/httpclienttest"

	"app/services/capture"
	"app/services/fetch"
	"app/tests"
)

const capturedPage = `<!doctype html><html><head>
<meta charset="iso-8859-1"><meta http-equiv="Content-Type" content="text/html">
<base href="https://cdn.example.com/site/">
<title>Captured</title>
<link rel="stylesheet" href="css/main.css" media="screen">
<link rel="preload" href="font.woff2" as="font">
<link rel="icon" href="/favicon.ico">
<script src="app.js"></script><script>alert(1)</script>
</head><body onload="start()">
<noscript>enable js</noscript><iframe src="https://ads.example.net/"></iframe>
<p onclick="track()">Hello <a href="next.html">next</a> <a href="javascript:void(0)">js</a> <a href="#top">top</a></p>
<img src="img/logo.png" srcset="img/logo@2x.png 2x" alt="logo">
<img src="img/missing.png" alt="missing">
</body></html>`

func TestAPageIsMadeSelfContainedAndInert(t *testing.T) {
	client := tests.New(t)
	httpclienttest.New(client).
		Respond("example.com/article", httpclienttest.Text(capturedPage).WithHeader("Content-Type", "text/html; charset=utf-8")).
		Respond("cdn.example.com/site/css/main.css", httpclienttest.
			Text("body{background:url(../bg.png)} .x{background:url('data:image/png;base64,AA==')}").
			WithHeader("Content-Type", "text/css")).
		Respond("cdn.example.com/site/img/logo.png", httpclienttest.
			Text("\x89PNG").
			WithHeader("Content-Type", "image/png")).
		Respond("*", httpclienttest.Status(404))

	captured, err := capture.Page(client.Context(), fetch.New(false), "https://example.com/article")
	if err != nil {
		t.Fatal(err)
	}
	out := string(captured.Body)

	if captured.ContentType != "text/html; charset=utf-8" {
		t.Errorf("the content type is %s", captured.ContentType)
	}
	if strings.Contains(out, "iso-8859-1") || strings.Contains(strings.ToLower(out), "http-equiv") {
		t.Errorf("the page's own charset is kept:\n%s", out)
	}
	for _, gone := range []string{
		"<script",
		"alert(1)",
		"<noscript",
		"<iframe",
		"<base",
		"onload",
		"onclick",
		"javascript:",
		"preload",
	} {
		if strings.Contains(out, gone) {
			t.Errorf("%s should be gone:\n%s", gone, out)
		}
	}
	for _, kept := range []string{
		`<head><meta charset="utf-8"/><!-- Basic capture of https://example.com/article at `,
		`<style media="screen">body{background:url("https://cdn.example.com/site/bg.png")}`,
		`url('data:image/png;base64,AA==')`,
		`<img src="data:image/png;base64,iVBORw==" alt="logo"/>`,
		`src="https://cdn.example.com/site/img/missing.png"`,
		`href="https://cdn.example.com/site/next.html"`,
		`href="#top"`,
		`href="https://cdn.example.com/favicon.ico"`,
		"<!DOCTYPE html><html>",
		"<title>Captured</title>",
		"Hello",
	} {
		if !strings.Contains(out, kept) {
			t.Errorf("%s is missing:\n%s", kept, out)
		}
	}
}

func TestAPDFIsKeptAsItIs(t *testing.T) {
	client := tests.New(t)
	httpclienttest.New(client).Respond("example.com/paper.pdf", httpclienttest.
		Text("%PDF-1.4 body").
		WithHeader("Content-Type", "application/pdf"))

	captured, err := capture.Page(client.Context(), fetch.New(false), "https://example.com/paper.pdf")
	if err != nil {
		t.Fatal(err)
	}

	if captured.ContentType != "application/pdf" || string(captured.Body) != "%PDF-1.4 body" {
		t.Errorf("got %s: %q", captured.ContentType, captured.Body)
	}
}

func TestAPageWithoutAContentTypeIsRecognizedByItsContents(t *testing.T) {
	client := tests.New(t)
	httpclienttest.New(client).
		Respond("example.com/paper", httpclienttest.Text("%PDF-1.4 body")).
		Respond("example.com/page", httpclienttest.Text("<!DOCTYPE html><p>Hello</p>")).
		Respond("example.com/data", httpclienttest.Text("a,b,c"))
	fetcher := fetch.New(false)

	paper, err := capture.Page(client.Context(), fetcher, "https://example.com/paper")
	if err != nil || paper.ContentType != "application/pdf" {
		t.Errorf("got %+v, %v", paper, err)
	}
	page, err := capture.Page(client.Context(), fetcher, "https://example.com/page")
	if err != nil || page.ContentType != "text/html; charset=utf-8" {
		t.Fatalf("got %+v, %v", page, err)
	}
	complete := regexp.MustCompile(`^<!DOCTYPE html><html><head><meta charset="utf-8"/>` +
		`<!-- Basic capture of https://example\.com/page at \d+ --></head><body><p>Hello</p></body></html>$`)
	if !complete.Match(page.Body) {
		t.Errorf("got %s", page.Body)
	}
	if _, err := capture.Page(client.Context(), fetcher, "https://example.com/data"); !errors.Is(err, capture.ErrUnsupported) {
		t.Errorf("got %v", err)
	}
}

func TestAPageInAnotherEncodingIsReadAsUTF8(t *testing.T) {
	client := tests.New(t)
	httpclienttest.New(client).Respond("example.com/latin1", httpclienttest.
		Text("<html><head><meta charset=\"iso-8859-1\"><title>Caf\xe9</title></head><body><p>na\xefve \u00fcber</p></body></html>").
		WithHeader("Content-Type", "text/html; charset=iso-8859-1"))

	captured, err := capture.Page(client.Context(), fetch.New(false), "https://example.com/latin1")
	if err != nil {
		t.Fatal(err)
	}
	out := string(captured.Body)

	if captured.ContentType != "text/html; charset=utf-8" || !utf8.ValidString(out) {
		t.Errorf("got %s: %q", captured.ContentType, out)
	}
	for _, kept := range []string{`<meta charset="utf-8"/>`, "<title>Caf\ufffd</title>", "<p>na\ufffdve \u00fcber</p>"} {
		if !strings.Contains(out, kept) {
			t.Errorf("%s is missing:\n%s", kept, out)
		}
	}
	if strings.Contains(out, "iso-8859-1") {
		t.Errorf("the page's own charset is kept:\n%s", out)
	}
}

func TestOnlyWhatThePageShowsWithoutScriptsIsFetched(t *testing.T) {
	client := tests.New(t)
	fake := httpclienttest.New(client).
		Respond("example.com/quiet", httpclienttest.
			Text(`<noscript><img src="/noscript.png"></noscript><iframe><img src="/iframe.png"></iframe>`+
				`<template><img src="/template.png"></template><img src="data:image/png;base64,AA==">`+
				`<img src="/shown.png"><img src="/shown.png"><link rel="stylesheet prefetch" href="/a.css">`).
			WithHeader("Content-Type", "text/html")).
		Respond("*", httpclienttest.Status(404))

	if _, err := capture.Page(client.Context(), fetch.New(false), "https://example.com/quiet"); err != nil {
		t.Fatal(err)
	}

	fake.AssertSentCount(4)
	for _, url := range []string{"/quiet", "/a.css", "/template.png", "/shown.png"} {
		fake.AssertSent(func(request *httpclienttest.Request) bool {
			return request.URL == "https://example.com"+url
		})
	}
}

func TestAPageNestedTooDeepCannotBeCaptured(t *testing.T) {
	client := tests.New(t)
	httpclienttest.New(client).Respond("example.com/deep", httpclienttest.
		Text("<!DOCTYPE html>"+strings.Repeat("<div>", 600)).
		WithHeader("Content-Type", "text/html"))

	_, err := capture.Page(client.Context(), fetch.New(false), "https://example.com/deep")

	var reason *capture.Error
	if !errors.As(err, &reason) || !reason.IsPermanent() {
		t.Errorf("got %v", err)
	}
}

func TestPagesThatCannotBeCapturedSayWhy(t *testing.T) {
	client := tests.New(t)
	httpclienttest.New(client).
		Respond("example.com/gone", httpclienttest.Status(404)).
		Respond("example.com/down", httpclienttest.Status(503)).
		Respond("example.com/image.png", httpclienttest.Text("\x01\x02\x03").WithHeader("Content-Type", "image/png"))
	fetcher := fetch.New(false)

	reasons := map[string]struct {
		message   string
		permanent bool
	}{
		"https://example.com/gone":      {"the page answered with status 404", true},
		"https://example.com/down":      {"the page answered with status 503", false},
		"https://example.com/image.png": {"the page's content type cannot be captured", true},
	}
	for url, want := range reasons {
		_, err := capture.Page(client.Context(), fetcher, url)

		var reason *capture.Error
		if !errors.As(err, &reason) {
			t.Errorf("%s: %v is not a capture error", url, err)
			continue
		}
		if reason.Error() != want.message || reason.IsPermanent() != want.permanent {
			t.Errorf("%s: got %q (permanent: %t)", url, reason.Error(), reason.IsPermanent())
		}
	}
}
