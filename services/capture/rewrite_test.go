package capture

import (
	"net/url"
	"testing"
)

func TestOnlyWhatChangesIsRewritten(t *testing.T) {
	base, _ := url.Parse("https://example.com/blog/post")
	none := resources{}

	pages := map[string]string{
		// Kept as written.
		"<!DOCTYPE html>\n<HTML lang=en><BODY class='a  b'><!-- note --><p>1 &lt; 2 &amp; 3</P><br/></BODY></HTML>": "<!DOCTYPE html>\n<HTML lang=en><BODY class='a  b'><!-- note --><p>1 &lt; 2 &amp; 3</P><br/></BODY></HTML>",
		`<a href="#top" data-on="x">top</a><img src="data:image/png;base64,AA==">`:                                  `<a href="#top" data-on="x">top</a><img src="data:image/png;base64,AA==">`,
		`<a href="https://example.com/a?x=1&amp;y=2">same</a>`:                                                      `<a href="https://example.com/a?x=1&amp;y=2">same</a>`,
		// Made absolute, with the other attributes kept.
		`<A HREF='../a?x=1&amp;y="2"' title="It's">a</A>`: `<a href="https://example.com/a?x=1&amp;y=&#34;2&#34;" title="It&#39;s">a</A>`,
		`<img src=logo.png alt=logo />`:                   `<img src="https://example.com/blog/logo.png" alt="logo"/>`,
		// Made inert.
		`<SCRIPT>if (a < b) document.write("<p>")</SCRIPT><p ONCLICK="go()" on="kept">x</p>`: `<p on="kept">x</p>`,
		`<a href=" JavaScript:go()">x</a><form action="/go" onsubmit="check()"></form>`:      `<a>x</a><form action="/go"></form>`,
		`<p>before</p><script>never closed <p>after</p>`:                                     `<p>before</p>`,
		`<link rel="stylesheet prefetch" href="a.css"><link rel=stylesheet href=b.css>`:      `<link rel="stylesheet" href="https://example.com/blog/b.css">`,
		`<meta name="viewport" content="width=device-width"><meta CHARSET=latin1>`:           `<meta name="viewport" content="width=device-width">`,
	}
	for source, want := range pages {
		got, err := rewrite(source, base, none, "")
		if err != nil {
			t.Fatal(err)
		}
		if got != want {
			t.Errorf("rewriting %s\n got %s\nwant %s", source, got, want)
		}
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
