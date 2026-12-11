package query_test

import (
	"errors"
	"reflect"
	"testing"

	"app/support/query"
)

func canonical(t *testing.T, text string) string {
	t.Helper()

	expr, err := query.Parse(text)
	if err != nil {
		t.Fatalf("Parse(%q): %v", text, err)
	}
	if expr == nil {
		return ""
	}

	return expr.String()
}

func TestQueriesParseToTheirCanonicalForm(t *testing.T) {
	cases := []struct{ query, expected string }{
		{"", ""},
		{"   ", ""},
		{"programming", "programming"},
		{"programming and books", "(and programming books)"},
		{"programming or books", "(or programming books)"},
		{"not programming", "(not programming)"},
		{"programming or books and streaming", "(or programming (and books streaming))"},
		{"not programming and books", "(and (not programming) books)"},
		{"a and b and c", "(and (and a b) c)"},
		{"a or b or c", "(or (or a b) c)"},
		{"not not a", "(not (not a))"},
		{"(a)", "a"},
		{"((a))", "a"},
		{"(a or b) and c", "(and (or a b) c)"},
		{"a and (b or c) and not client-side", "(and (and a (or b c)) (not client-side))"},
		{"a AND b OR c", "(or (and a b) c)"},
		{"a AND b OR c NOT d", "(or (and a b) (and c (not d)))"},
		{"a AND b OR c AND NOT d", "(or (and a b) (and c (not d)))"},
		{"123 and 456", "(and 123 456)"},
		{"test@example.com and file.txt", "(and test@example.com file.txt)"},
		{"https://example.com/foo/bar", "https://example.com/foo/bar"},
		{"https://github.com or https://gitlab.com", "(or https://github.com https://gitlab.com)"},
		{"android and notification", "(and android notification)"},
		{"android notarization", "(and android notarization)"},
		// Phrases.
		{`"good and bad"`, `"good and bad"`},
		{`'hello world'`, `"hello world"`},
		{`"good and bad" or programming`, `(or "good and bad" programming)`},
		{`programming and not "bad practices"`, `(and programming (not "bad practices"))`},
		{`("good morning" or "good evening") and coffee`, `(and (or "good morning" "good evening") coffee)`},
		{`"say \"hello\""`, `"say \"hello\""`},
		{`'don\'t worry'`, `"don't worry"`},
		{`"a\nb"`, `"a\nb"`},
		{`"a\qb"`, `"aqb"`},
		{`"unclosed quote`, `"unclosed quote"`},
		{`'!unread and !untagged'`, `"!unread and !untagged"`},
		// Tags and keywords.
		{"#python", "#python"},
		{"#Machine-Learning", "#machine-learning"},
		{"#Go !UNREAD", "(and #go !unread)"},
		{"not #x", "(not #x)"},
		{"#frontend or #backend", "(or #frontend #backend)"},
		{"(#frontend or #backend) and javascript", "(and (or #frontend #backend) javascript)"},
		{"!unread and !untagged", "(and !unread !untagged)"},
		{"not !unread", "(not !unread)"},
		{`"machine learning" and #python`, `(and "machine learning" #python)`},
		{"Hello #Tag", "(and Hello #tag)"},
		// Lone # and ! are dropped.
		{"#", ""},
		{"# ", ""},
		{"!", ""},
		{"python # and django", "(and python django)"},
		// Implicit AND.
		{"python machine learning", "(and (and python machine) learning)"},
		{"tutorial #python", "(and tutorial #python)"},
		{`"deep learning" #python tutorial`, `(and (and "deep learning" #python) tutorial)`},
		{"python tutorial or java guide", "(or (and python tutorial) (and java guide))"},
		{"a or b c", "(or a (and b c))"},
		{"not deprecated tutorial", "(and (not deprecated) tutorial)"},
		{"python tutorial not deprecated", "(and (and python tutorial) (not deprecated))"},
		{"(python tutorial) or java", "(or (and python tutorial) java)"},
		{
			"machine learning and (python or r) tutorial #beginner",
			"(and (and (and (and machine learning) (or python r)) tutorial) #beginner)",
		},
		{
			"frontend and (react or vue or angular) and not jquery",
			"(and (and frontend (or (or react vue) angular)) (not jquery))",
		},
		// Terms split at special characters.
		{"foo#bar", "(and foo #bar)"},
		{"foo(bar)", "(and foo bar)"},
		{"  a   and    b  ", "(and a b)"},
	}

	for _, c := range cases {
		if got := canonical(t, c.query); got != c.expected {
			t.Errorf("Parse(%q) = %s, want %s", c.query, got, c.expected)
		}
	}
}

func TestEmptyQueriesAreNil(t *testing.T) {
	for _, text := range []string{"", "  \t\n", "#", "!"} {
		expr, err := query.Parse(text)
		if expr != nil || err != nil {
			t.Errorf("Parse(%q) = %v, %v, want nil, nil", text, expr, err)
		}
	}
}

func TestTheTreeHasTheExpectedShape(t *testing.T) {
	cases := []struct {
		query    string
		expected query.Expr
	}{
		{"#Go !UNREAD", query.And{Left: query.Tag{Name: "go"}, Right: query.Keyword{Name: "unread"}}},
		{`a or "b c"`, query.Or{Left: query.Term{Text: "a"}, Right: query.Term{Text: "b c", Phrase: true}}},
		{"not #x", query.Not{Inner: query.Tag{Name: "x"}}},
	}

	for _, c := range cases {
		expr, err := query.Parse(c.query)
		if err != nil || !reflect.DeepEqual(expr, c.expected) {
			t.Errorf("Parse(%q) = %#v, %v, want %#v", c.query, expr, err, c.expected)
		}
	}
}

func TestTermsKeepTheirCase(t *testing.T) {
	expr, err := query.Parse("API")
	if err != nil || expr != (query.Term{Text: "API"}) {
		t.Errorf(`Parse("API") = %#v, %v`, expr, err)
	}
}

func TestMalformedQueriesReportWhatAndWhere(t *testing.T) {
	cases := []struct {
		query    string
		message  string
		position int
	}{
		{"(a and b", "expected ')' but found end of query", 8},
		{"a and b)", "unexpected ')'", 7},
		{"()", "unexpected ')'", 1},
		{"and", "unexpected 'and'", 0},
		{"a and", "unexpected end of query", 5},
		{"a and or b", "unexpected 'or'", 6},
		{"not", "unexpected end of query", 3},
		{"a or", "unexpected end of query", 4},
		{"  (a", "expected ')' but found end of query", 2},
	}

	for _, c := range cases {
		expr, err := query.Parse(c.query)
		var syntax *query.SyntaxError
		if !errors.As(err, &syntax) {
			t.Errorf("Parse(%q) = %v, %v, want a syntax error", c.query, expr, err)
			continue
		}
		if expr != nil || syntax.Message != c.message || syntax.Position != c.position {
			t.Errorf("Parse(%q) = %v, %#v, want %q at %d", c.query, expr, syntax, c.message, c.position)
		}
	}

	_, err := query.Parse("(a")
	if err == nil || err.Error() != "expected ')' but found end of query at position 2" {
		t.Errorf(`Parse("(a") error = %v`, err)
	}
}

func TestPositionsCountCharactersNotBytes(t *testing.T) {
	_, err := query.Parse("é )")
	var syntax *query.SyntaxError
	if !errors.As(err, &syntax) || syntax.Position != 2 {
		t.Errorf(`Parse("é )") error = %v, want position 2`, err)
	}
}

func TestPhrasesAreQuotedWithEscapes(t *testing.T) {
	cases := []struct{ text, expected string }{
		{`back\slash`, `"back\\slash"`},
		{"tab\tand\rreturn", `"tab\tand\rreturn"`},
		{"bell\a", `"bell\u{7}"`},
		{"nul\x00", `"nul\0"`},
		{"café 测试", `"café 测试"`},
		{"é", `"e\u{301}"`},
		{"no break", `"no\u{a0}break"`},
	}

	for _, c := range cases {
		if got := (query.Term{Text: c.text, Phrase: true}).String(); got != c.expected {
			t.Errorf("Term{%q}.String() = %s, want %s", c.text, got, c.expected)
		}
	}
}
