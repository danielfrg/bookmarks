package capture

import (
	"net/url"
	"strings"
	"testing"

	"golang.org/x/net/html"
)

// rewritten is the page after rewrite, as it is saved.
func rewritten(t *testing.T, source string, found resources) string {
	t.Helper()
	base, _ := url.Parse("https://example.com/blog/post")
	doc, err := html.Parse(strings.NewReader(source))
	if err != nil {
		t.Fatal(err)
	}
	rewrite(doc, base, found)
	var out strings.Builder
	if err := html.Render(&out, doc); err != nil {
		t.Fatal(err)
	}

	return out.String()
}

func TestAPageIsRewrittenAsACompleteDocument(t *testing.T) {
	pages := map[string]string{
		// Kept, in normal form.
		"<!DOCTYPE html>\n<HTML lang=en><BODY class='a  b'><!-- note --><p>1 &lt; 2 &amp; 3</P><br/></BODY></HTML>": `<!DOCTYPE html><html lang="en"><head></head><body class="a  b"><!-- note --><p>1 &lt; 2 &amp; 3</p><br/></body></html>`,
		`<a href="#top" data-on="x">top</a><img src="data:image/png;base64,AA==">`:                                  `<html><head></head><body><a data-on="x" href="#top">top</a><img src="data:image/png;base64,AA=="/></body></html>`,
		`<a href="https://example.com/a?x=1&amp;y=2">same</a>`:                                                      `<html><head></head><body><a href="https://example.com/a?x=1&amp;y=2">same</a></body></html>`,
		// Made absolute, with the other attributes kept.
		`<A HREF='../a?x=1&amp;y="2"' title="It's">a</A>`: `<html><head></head><body><a href="https://example.com/a?x=1&amp;y=&#34;2&#34;" title="It&#39;s">a</a></body></html>`,
		`<img src=logo.png alt=logo />`:                   `<html><head></head><body><img src="https://example.com/blog/logo.png" alt="logo"/></body></html>`,
		// Made inert.
		`<SCRIPT>if (a < b) document.write("<p>")</SCRIPT><p ONCLICK="go()" on="kept">x</p>`: `<html><head></head><body><p on="kept">x</p></body></html>`,
		`<a href=" JavaScript:go()">x</a><form action="/go" onsubmit="check()"></form>`:      `<html><head></head><body><a>x</a><form action="/go"></form></body></html>`,
		`<p>before</p><script>never closed <p>after</p>`:                                     `<html><head></head><body><p>before</p></body></html>`,
		`<p>cut off</p><a href="next`:                                                        `<html><head></head><body><p>cut off</p></body></html>`,
		`<link rel="stylesheet prefetch" href="a.css"><link rel=stylesheet href=b.css>`:      `<html><head><link rel="stylesheet" href="https://example.com/blog/b.css"/></head><body></body></html>`,
		`<meta name="viewport" content="width=device-width"><meta CHARSET=latin1>`:           `<html><head><meta name="viewport" content="width=device-width"/></head><body></body></html>`,
		// With scripting on, what a <noscript> holds is text, and goes away with it.
		`<head><noscript><link rel=stylesheet href=a.css><p>in head</p></noscript></head><p>x</p><noscript><img src=a.png></noscript>`: `<html><head></head><body><p>x</p></body></html>`,
		// Text where whitespace and markup characters matter.
		"<pre>\n\n  a\n\tb <b>c</b>\n</pre><textarea>\n <p>&amp;</p>\n</textarea>": "<html><head></head><body><pre>\n\n  a\n\tb <b>c</b>\n</pre><textarea> &lt;p&gt;&amp;&lt;/p&gt;\n</textarea></body></html>",
		`<style>a > b::before { content: "<&" }</style><title>a &amp; <b></title>`: `<html><head><style>a > b::before { content: "<&" }</style><title>a &amp; &lt;b&gt;</title></head><body></body></html>`,
		// Inline SVG and MathML keep their names and namespaced attributes, under the same rules.
		`<svg viewBox="0 0 1 1" onload="go()"><script>go()</script><a href="/a" xlink:href="b"><foreignObject><p>x</p></foreignObject><path d="M0 0"/></a></svg>`: `<html><head></head><body><svg viewBox="0 0 1 1"><a href="https://example.com/a" xlink:href="b"><foreignObject><p>x</p></foreignObject><path d="M0 0"></path></a></svg></body></html>`,
		`<math><mi>x</mi><annotation-xml encoding="text/html"><img src=a.png></annotation-xml></math>`:                                                            `<html><head></head><body><math><mi>x</mi><annotation-xml encoding="text/html"><img src="https://example.com/blog/a.png"/></annotation-xml></math></body></html>`,
		// A <template> keeps what it holds.
		`<template><tr onclick="go()"><td><a href=a>a</a></td></tr><script>go()</script></template>`: `<html><head><template><tr><td><a href="https://example.com/blog/a">a</a></td></tr></template></head><body></body></html>`,
	}
	for source, want := range pages {
		if got := rewritten(t, source, resources{}); got != want {
			t.Errorf("rewriting %s\n got %s\nwant %s", source, got, want)
		}
	}
}

func TestFetchedResourcesAreInlined(t *testing.T) {
	found := resources{
		stylesheets: map[string]string{"https://example.com/blog/a.css": `a > b { content: "</style><script>" }`},
		images:      map[string]string{"https://example.com/blog/a.png": "data:image/png;base64,AA=="},
	}
	source := `<link rel=stylesheet href=a.css media="(min-width: 1px)" onload="go()"><link rel=icon href=a.css>` +
		`<img src=a.png srcset="b.png 2x" alt="a"><img src=b.png>`
	want := `<html><head><style media="(min-width: 1px)">a > b { content: "<\/style><script>" }</style>` +
		`<link rel="icon" href="https://example.com/blog/a.css"/></head>` +
		`<body><img src="data:image/png;base64,AA==" alt="a"/><img src="https://example.com/blog/b.png"/></body></html>`

	if got := rewritten(t, source, found); got != want {
		t.Errorf("got %s\nwant %s", got, want)
	}
}

func TestTheHeaderGoesFirstInTheHead(t *testing.T) {
	doc, _ := html.Parse(strings.NewReader(`<title>t</title><p>x</p>`))
	prepend(doc, " Basic capture of https://example.com/a--><script>?b=1&c=2 at 1 ")
	var out strings.Builder
	if err := html.Render(&out, doc); err != nil {
		t.Fatal(err)
	}

	want := `<html><head><meta charset="utf-8"/><!-- Basic capture of https://example.com/a--&gt;<script>?b=1&amp;c=2 at 1 --><title>t</title></head><body><p>x</p></body></html>`
	if out.String() != want {
		t.Errorf("got %s\nwant %s", out.String(), want)
	}
}

func TestStylesheetReferencesAreMadeAbsolute(t *testing.T) {
	sheets := map[string]string{
		`a{background:url(img/a.png)}`:                 `a{background:url("https://cdn.example.com/css/img/a.png")}`,
		`a{background:url( '/b.png' )} b{c:url("#d")}`: `a{background:url("https://cdn.example.com/b.png")} b{c:url("#d")}`,
		`a{background:url(data:image/png;base64,AA==)`: `a{background:url(data:image/png;base64,AA==)`,
		`a{background:url(never-closed`:                `a{background:url(never-closed`,
		`a{color:red}`:                                 `a{color:red}`,
	}
	for css, want := range sheets {
		if got := absolutizeCSS(css, "https://cdn.example.com/css/main.css"); got != want {
			t.Errorf("got %s, want %s", got, want)
		}
	}
}
