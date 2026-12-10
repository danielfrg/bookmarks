use app::models::Tag;
use app::support::auto_tags::auto_tags;

fn tags(rules: &str, url: &str) -> Vec<String> {
    Tag::normalize_names(auto_tags(rules, url))
}

#[test]
fn a_host_matches_itself_and_its_subdomains() {
    assert_eq!(
        tags("example.com example\ntest.com test", "https://example.com/"),
        ["example"]
    );
    assert_eq!(tags("example.com example", "https://example.com:8080/"), ["example"]);
    assert_eq!(tags("EXAMPLE.com example", "https://example.com/"), ["example"]);
    assert_eq!(
        tags(
            "example.com example\ntest.example.com test\nsome.example.com some",
            "https://test.example.com/"
        ),
        ["example", "test"]
    );
}

#[test]
fn a_host_does_not_match_a_longer_name_or_a_path() {
    assert!(tags("example.com example", "https://example.com.bad-website.example/").is_empty());
    assert!(tags("example.com example", "https://notexample.com/").is_empty());
    assert!(tags("example.com example", "https://test.com/example.com").is_empty());
}

#[test]
fn a_url_without_a_scheme_or_host_matches_nothing() {
    assert!(tags("example.com example", "https://").is_empty());
    assert!(tags("example.com example", "example.com").is_empty());
    assert!(tags("", "https://example.com/").is_empty());
}

#[test]
fn every_tag_of_a_rule_is_added() {
    assert_eq!(
        tags("example.com one two three", "https://example.com/"),
        ["one", "three", "two"]
    );
    assert!(tags("example.com", "https://example.com/").is_empty());
}

#[test]
fn an_international_host_matches_in_either_spelling() {
    assert_eq!(
        tags("रजिस्ट्री.भारत tag1", "https://www.xn--81bg3cc2b2bk5hb.xn--h2brj9c/"),
        ["tag1"]
    );
    assert_eq!(
        tags("xn--81bg3cc2b2bk5hb.xn--h2brj9c tag1", "https://www.रजिस्ट्री.भारत/"),
        ["tag1"]
    );
}

#[test]
fn a_path_is_a_prefix() {
    let rules = "example.com/one one\nexample.com/two two\ntest.com test";
    assert_eq!(tags(rules, "https://example.com/one/"), ["one"]);
    assert_eq!(tags(rules, "https://example.com/one/two"), ["one"]);
    assert_eq!(tags("example.com/One one", "https://example.com/one/"), ["one"]);
}

#[test]
fn the_scheme_of_a_pattern_is_ignored() {
    assert_eq!(
        tags(
            "https://example.com/ https\nhttp://example.com/ http",
            "http://example.com/"
        ),
        ["http", "https"]
    );
}

#[test]
fn every_query_parameter_of_a_pattern_must_be_in_the_url() {
    let rules = "example.com/page?a=b tag1     # matches a=b
example.com/page?a=c&c=d tag2 # both are there
example.com/page?c=d&l=p tag3 # l=p is not
example.com/page?a=bb tag4    # bb is not b
example.com/page?a=b&a=c tag5 # both values of a
example.com/page?a=B tag6     # case does not matter
example.com/page?A=b tag7     # nor in the name";

    assert_eq!(
        tags(rules, "https://example.com/page/some?z=x&a=b&v=b&c=d&o=p&a=c"),
        ["tag1", "tag2", "tag5", "tag6", "tag7"]
    );
}

#[test]
fn a_query_parameter_without_a_value_matches_any_value() {
    assert_eq!(
        tags(
            "example.com/page?a= tag1\nexample.com/page?b= tag2",
            "https://example.com/page/some?a=value"
        ),
        ["tag1"]
    );
}

#[test]
fn query_values_are_compared_decoded() {
    assert_eq!(
        tags(
            "example.com/page?a=йцу tag1\nexample.com/page?a=%D0%B9%D1%86%D1%83 tag2",
            "https://example.com/page?a=%D0%B9%D1%86%D1%83"
        ),
        ["tag1", "tag2"]
    );
}

#[test]
fn a_fragment_is_a_prefix() {
    let rules = "example.com/#/section/1 section1\nexample.com/#/section/2 section2";
    assert_eq!(tags(rules, "https://example.com/#/section/1"), ["section1"]);
    assert_eq!(
        tags("example.com/#/section section", "https://example.com/#/section/1"),
        ["section"]
    );
    assert_eq!(
        tags("example.com/#SECTION section", "https://example.com/#section"),
        ["section"]
    );
}

#[test]
fn comments_and_blank_lines_are_skipped() {
    assert_eq!(
        tags(
            "example.com/#section1 section1 #This is a comment",
            "https://example.com/#section1"
        ),
        ["section1"]
    );
    assert_eq!(
        tags("# comment\r\n\r\nexample.com Go, Web\r\n", "https://example.com/"),
        ["go", "web"]
    );
}
