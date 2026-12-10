use app::services::reader::{ReaderError, count_words, extract, page};

fn fixture(name: &str) -> Vec<u8> {
    std::fs::read(format!("{}/tests/fixtures/{name}", env!("CARGO_MANIFEST_DIR"))).unwrap()
}

#[test]
fn an_article_becomes_markdown_without_its_surroundings() {
    let text = extract("text/html", &fixture("article.html"), "https://example.com/post").unwrap();

    assert!(
        text.markdown.contains("## Why readable text matters"),
        "{}",
        text.markdown
    );
    assert!(
        text.markdown
            .contains("[full deep dive article](https://example.com/deep-dive)"),
        "{}",
        text.markdown
    );
    for unwanted in ["About Us Menu", "Subscribe to our newsletter", "data:image", "!["] {
        assert!(!text.markdown.contains(unwanted), "should not contain {unwanted:?}");
    }
    assert!(!text.title.is_empty());
    // The article body is about 430 words, heading and link text included.
    assert!((387..=473).contains(&text.word_count), "word count {}", text.word_count);
}

#[test]
fn a_pdf_becomes_paragraphs() {
    let text = extract("application/pdf", &fixture("hello.pdf"), "").unwrap();

    assert!(text.markdown.contains("Hello reader"), "{}", text.markdown);
}

#[test]
fn content_that_cannot_be_read_is_an_error() {
    let pdf = fixture("hello.pdf");

    assert_eq!(
        extract("text/html", b"", "https://example.com/"),
        Err(ReaderError::NoContent)
    );
    assert_eq!(
        extract(
            "text/html",
            b"<html><body><nav><a href=\"/\">Home</a><a href=\"/about\">About</a></nav></body></html>",
            "https://example.com/"
        ),
        Err(ReaderError::NoContent)
    );
    assert_eq!(
        extract("image/png", b"\x89PNG", "https://example.com/"),
        Err(ReaderError::Unsupported)
    );
    assert!(extract("application/pdf", &pdf[..pdf.len() / 2], "").is_err());
    assert!(extract("application/pdf", b"not a pdf at all", "").is_err());
}

#[test]
fn words_are_counted_without_link_targets_or_markup() {
    assert_eq!(
        count_words("# Title\n\n- one [two](https://example.com/a b) three\n\n> | --- |"),
        4
    );
    assert_eq!(count_words(""), 0);
}

#[test]
fn text_is_paged_at_paragraph_breaks() {
    let text = "first paragraph\n\nsecond paragraph\n\nthird";

    let all = page(text, 0, 0).unwrap();
    assert_eq!(all.markdown, text);
    assert_eq!(all.total_chars, text.chars().count());
    assert_eq!(all.next_offset, None);

    let first = page(text, 0, 20).unwrap();
    assert_eq!(first.markdown, "first paragraph\n\n");
    assert_eq!(first.next_offset, Some(17));

    let second = page(text, 17, 20).unwrap();
    assert_eq!(second.markdown, "second paragraph\n\n");
    let last = page(text, second.next_offset.unwrap(), 20).unwrap();
    assert_eq!(last.markdown, "third");
    assert_eq!(last.next_offset, None);

    // No paragraph break in the window: cut at the limit, counted in characters.
    let accents = "ééééé ééééé";
    let cut = page(accents, 0, 4).unwrap();
    assert_eq!(cut.markdown, "éééé");
    assert_eq!(cut.next_offset, Some(4));

    assert_eq!(page(text, text.chars().count(), 10).unwrap().markdown, "");
    assert!(page(text, text.chars().count() + 1, 10).is_none());
}
