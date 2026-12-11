package autotags_test

import (
	"slices"
	"testing"

	"app/models"
	"app/support/autotags"
)

type tagsCase struct {
	rules, url string
	expected   []string
}

func checkTags(t *testing.T, cases ...tagsCase) {
	t.Helper()

	for _, c := range cases {
		got := models.NormalizeTagNames(autotags.Tags(c.rules, c.url)...)
		if !slices.Equal(got, c.expected) {
			t.Errorf("Tags(%q, %q) = %q, want %q", c.rules, c.url, got, c.expected)
		}
	}
}

func TestAHostMatchesItselfAndItsSubdomains(t *testing.T) {
	checkTags(t,
		tagsCase{"example.com example\ntest.com test", "https://example.com/", []string{"example"}},
		tagsCase{"example.com example", "https://example.com:8080/", []string{"example"}},
		tagsCase{"EXAMPLE.com example", "https://example.com/", []string{"example"}},
		tagsCase{
			"example.com example\ntest.example.com test\nsome.example.com some",
			"https://test.example.com/",
			[]string{"example", "test"},
		},
	)
}

func TestAHostDoesNotMatchALongerNameOrAPath(t *testing.T) {
	checkTags(t,
		tagsCase{"example.com example", "https://example.com.bad-website.example/", []string{}},
		tagsCase{"example.com example", "https://notexample.com/", []string{}},
		tagsCase{"example.com example", "https://test.com/example.com", []string{}},
	)
}

func TestAURLWithoutASchemeOrHostMatchesNothing(t *testing.T) {
	checkTags(t,
		tagsCase{"example.com example", "https://", []string{}},
		tagsCase{"example.com example", "example.com", []string{}},
		tagsCase{"", "https://example.com/", []string{}},
	)
}

func TestEveryTagOfARuleIsAdded(t *testing.T) {
	checkTags(t,
		tagsCase{"example.com one two three", "https://example.com/", []string{"one", "three", "two"}},
		tagsCase{"example.com", "https://example.com/", []string{}},
	)
}

func TestAnInternationalHostMatchesInEitherSpelling(t *testing.T) {
	checkTags(t,
		tagsCase{"रजिस्ट्री.भारत tag1", "https://www.xn--81bg3cc2b2bk5hb.xn--h2brj9c/", []string{"tag1"}},
		tagsCase{"xn--81bg3cc2b2bk5hb.xn--h2brj9c tag1", "https://www.रजिस्ट्री.भारत/", []string{"tag1"}},
	)
}

func TestAPathIsAPrefix(t *testing.T) {
	rules := "example.com/one one\nexample.com/two two\ntest.com test"
	checkTags(t,
		tagsCase{rules, "https://example.com/one/", []string{"one"}},
		tagsCase{rules, "https://example.com/one/two", []string{"one"}},
		tagsCase{"example.com/One one", "https://example.com/one/", []string{"one"}},
	)
}

func TestTheSchemeOfAPatternIsIgnored(t *testing.T) {
	checkTags(t, tagsCase{
		"https://example.com/ https\nhttp://example.com/ http",
		"http://example.com/",
		[]string{"http", "https"},
	})
}

func TestEveryQueryParameterOfAPatternMustBeInTheURL(t *testing.T) {
	rules := `example.com/page?a=b tag1     # matches a=b
example.com/page?a=c&c=d tag2 # both are there
example.com/page?c=d&l=p tag3 # l=p is not
example.com/page?a=bb tag4    # bb is not b
example.com/page?a=b&a=c tag5 # both values of a
example.com/page?a=B tag6     # case does not matter
example.com/page?A=b tag7     # nor in the name`

	checkTags(t, tagsCase{
		rules,
		"https://example.com/page/some?z=x&a=b&v=b&c=d&o=p&a=c",
		[]string{"tag1", "tag2", "tag5", "tag6", "tag7"},
	})
}

func TestAQueryParameterWithoutAValueMatchesAnyValue(t *testing.T) {
	checkTags(t, tagsCase{
		"example.com/page?a= tag1\nexample.com/page?b= tag2",
		"https://example.com/page/some?a=value",
		[]string{"tag1"},
	})
}

func TestQueryValuesAreComparedDecoded(t *testing.T) {
	checkTags(t, tagsCase{
		"example.com/page?a=йцу tag1\nexample.com/page?a=%D0%B9%D1%86%D1%83 tag2",
		"https://example.com/page?a=%D0%B9%D1%86%D1%83",
		[]string{"tag1", "tag2"},
	})
}

func TestAFragmentIsAPrefix(t *testing.T) {
	rules := "example.com/#/section/1 section1\nexample.com/#/section/2 section2"
	checkTags(t,
		tagsCase{rules, "https://example.com/#/section/1", []string{"section1"}},
		tagsCase{"example.com/#/section section", "https://example.com/#/section/1", []string{"section"}},
		tagsCase{"example.com/#SECTION section", "https://example.com/#section", []string{"section"}},
	)
}

func TestCommentsAndBlankLinesAreSkipped(t *testing.T) {
	checkTags(t,
		tagsCase{
			"example.com/#section1 section1 #This is a comment",
			"https://example.com/#section1",
			[]string{"section1"},
		},
		tagsCase{"# comment\r\n\r\nexample.com Go, Web\r\n", "https://example.com/", []string{"go", "web"}},
	)
}
