//! Reader text: readable markdown extracted from a saved archive (an HTML page or a PDF), so it
//! can be searched and read by agents.

use lol_html::{RewriteStrSettings, element, rewrite_str};

/// Fewer words than this is not readable content.
const MIN_WORD_COUNT: usize = 20;
const MAX_INPUT_BYTES: usize = 50 << 20;

#[derive(Debug, PartialEq, Eq)]
pub struct Extracted {
    pub title: String,
    pub markdown: String,
    pub word_count: usize,
}

#[derive(Debug, PartialEq, Eq, thiserror::Error)]
pub enum ReaderError {
    #[error("no readable content")]
    NoContent,
    #[error("unsupported content type")]
    Unsupported,
    #[error("text could not be extracted")]
    Failed,
}

/// Converts an archive's contents to markdown. `page_url` resolves relative links in HTML.
/// CPU-bound: call it from a blocking task.
pub fn extract(content_type: &str, contents: &[u8], page_url: &str) -> Result<Extracted, ReaderError> {
    if contents.len() > MAX_INPUT_BYTES {
        return Err(ReaderError::Failed);
    }

    let (title, markdown) = match content_type {
        "text/html" | "application/xhtml+xml" => html(contents, page_url)?,
        "application/pdf" => (String::new(), pdf(contents)?),
        _ => return Err(ReaderError::Unsupported),
    };

    let word_count = count_words(&markdown);
    if word_count < MIN_WORD_COUNT {
        return Err(ReaderError::NoContent);
    }

    Ok(Extracted {
        title,
        markdown,
        word_count,
    })
}

fn html(contents: &[u8], page_url: &str) -> Result<(String, String), ReaderError> {
    let source = String::from_utf8_lossy(contents);
    if source.trim().is_empty() {
        return Err(ReaderError::NoContent);
    }

    let text_only = without_media(&source)?;
    let mut readability =
        dom_smoothie::Readability::new(text_only, Some(page_url), None).map_err(|_| ReaderError::NoContent)?;
    let article = readability.parse().map_err(|_| ReaderError::NoContent)?;
    let markdown = htmd::convert(article.content.as_ref()).map_err(|_| ReaderError::Failed)?;

    Ok((article.title.trim().to_owned(), markdown.trim().to_owned()))
}

/// Single-file archives inline images as data: URIs. Reader text is text only, so media elements
/// go before the page is parsed, which also keeps memory and output small.
fn without_media(source: &str) -> Result<String, ReaderError> {
    rewrite_str(
        source,
        RewriteStrSettings::new().append_element_content_handler(element!(
            "img, picture, svg, video, audio, canvas",
            |el| {
                el.remove();
                Ok(())
            }
        )),
    )
    .map_err(|_| ReaderError::Failed)
}

fn pdf(contents: &[u8]) -> Result<String, ReaderError> {
    // The PDF library can panic on malformed files...
    let text = std::panic::catch_unwind(|| pdf_extract::extract_text_from_mem(contents))
        .map_err(|_| ReaderError::Failed)?
        .map_err(|_| ReaderError::Failed)?;

    let markdown = paragraphs(&text);
    if markdown.is_empty() {
        return Err(ReaderError::NoContent);
    }

    Ok(markdown)
}

/// Joins consecutive non-blank lines into one paragraph, with a blank line between paragraphs.
fn paragraphs(text: &str) -> String {
    let mut paragraphs: Vec<String> = Vec::new();
    let mut current: Vec<&str> = Vec::new();
    for line in text.replace('\r', "\n").lines().chain([""]) {
        let line = line.trim();
        if !line.is_empty() {
            current.push(line);
            continue;
        }
        if !current.is_empty() {
            paragraphs.push(current.join(" "));
            current.clear();
        }
    }

    paragraphs.join("\n\n")
}

/// Counts whitespace-separated words, ignoring link targets and tokens that are only markdown
/// punctuation ("#", "-", ">", "|").
pub fn count_words(markdown: &str) -> usize {
    let mut without_targets = String::with_capacity(markdown.len());
    let mut rest = markdown;
    while let Some(start) = rest.find("](") {
        without_targets.push_str(&rest[..=start]);
        rest = match rest[start..].find(')') {
            Some(end) => &rest[start + end + 1..],
            None => "",
        };
    }
    without_targets.push_str(rest);

    without_targets
        .split_whitespace()
        .filter(|token| token.chars().any(char::is_alphanumeric))
        .count()
}

/// One page of reader text. Offsets and lengths count characters.
#[derive(Debug, PartialEq, Eq)]
pub struct TextPage {
    pub markdown: String,
    pub total_chars: usize,
    /// `None` on the last page.
    pub next_offset: Option<usize>,
}

/// Up to `max_chars` characters of `markdown` from `offset` (0 returns the rest). A page that
/// does not reach the end is cut after the last paragraph break in its window, when there is one.
/// `None` when `offset` is past the end.
pub fn page(markdown: &str, offset: usize, max_chars: usize) -> Option<TextPage> {
    let chars: Vec<char> = markdown.chars().collect();
    if offset > chars.len() {
        return None;
    }

    let rest = &chars[offset..];
    if max_chars == 0 || rest.len() <= max_chars {
        return Some(TextPage {
            markdown: rest.iter().collect(),
            total_chars: chars.len(),
            next_offset: None,
        });
    }

    let window: String = rest[..max_chars].iter().collect();
    let cut = window
        .rfind("\n\n")
        .map_or(max_chars, |index| window[..index + 2].chars().count());

    Some(TextPage {
        markdown: rest[..cut].iter().collect(),
        total_chars: chars.len(),
        next_offset: Some(offset + cut),
    })
}
