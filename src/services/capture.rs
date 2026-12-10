//! A basic capture: the page as the server sees it, without running JavaScript. Stylesheets and
//! images are inlined so the saved file stands alone. It is the fallback for links the browser
//! extension did not capture.

use std::collections::HashMap;

use lol_html::html_content::ContentType;
use lol_html::{RewriteStrSettings, element, rewrite_str};

use crate::services::fetch::{Fetched, Fetcher};

const MAX_PAGE_BYTES: usize = 15 << 20;
const MAX_RESOURCE_BYTES: usize = 5 << 20;
const MAX_TOTAL_BYTES: usize = 25 << 20;
const MAX_RESOURCES: usize = 100;

pub struct Capture {
    pub content_type: &'static str,
    pub body: Vec<u8>,
}

#[derive(Debug, thiserror::Error)]
pub enum CaptureError {
    /// The page answered with a status outside 2xx.
    #[error("the page answered with status {0}")]
    Status(u16),
    #[error("the page is too large")]
    TooLarge,
    #[error("the page's content type cannot be captured")]
    Unsupported,
}

impl CaptureError {
    /// Trying again will not help.
    pub const fn is_permanent(&self) -> bool {
        match self {
            Self::Status(status) => *status >= 400 && *status < 500,
            Self::TooLarge | Self::Unsupported => true,
        }
    }
}

/// Captures the page at `url`: a PDF as it is, an HTML page as self-contained UTF-8 HTML.
pub async fn capture(fetcher: &Fetcher, url: &str) -> laravel::Result<Capture> {
    let page = fetcher.get(url, MAX_PAGE_BYTES).await?;
    if !page.is_success() {
        return Err(CaptureError::Status(page.status).into());
    }
    if page.truncated {
        return Err(CaptureError::TooLarge.into());
    }

    match media_type(&page).as_str() {
        "application/pdf" => Ok(Capture {
            content_type: "application/pdf",
            body: page.body,
        }),
        "text/html" | "application/xhtml+xml" => {
            let source = String::from_utf8_lossy(&page.body).into_owned();
            let base = base_url(&source, &page.final_url)?;
            let resources = Resources::fetch(fetcher, &source, &base).await?;
            let html = rewrite(&source, &base, &resources, url)?;

            Ok(Capture {
                content_type: "text/html; charset=utf-8",
                body: html.into_bytes(),
            })
        }
        _ => Err(CaptureError::Unsupported.into()),
    }
}

fn media_type(page: &Fetched) -> String {
    let declared = page.media_type();
    if !declared.is_empty() {
        return declared;
    }

    let head = String::from_utf8_lossy(&page.body[..page.body.len().min(512)]).to_lowercase();
    if page.body.starts_with(b"%PDF-") {
        "application/pdf".to_owned()
    } else if head.contains("<html") || head.contains("<!doctype html") {
        "text/html".to_owned()
    } else {
        String::new()
    }
}

/// The URL that relative references resolve against: `<base href>` when the page has one.
fn base_url(source: &str, page_url: &str) -> laravel::Result<url::Url> {
    let page = url::Url::parse(page_url).map_err(|_| laravel::Error::msg("the page URL is not valid"))?;

    let mut href: Option<String> = None;
    rewrite_str(
        source,
        RewriteStrSettings::new().append_element_content_handler(element!("base[href]", |el| {
            if href.is_none() {
                href = el.get_attribute("href").filter(|value| !value.trim().is_empty());
            }
            Ok(())
        })),
    )
    .map_err(|error| laravel::Error::msg(format!("the page could not be parsed: {error}")))?;

    Ok(href.and_then(|href| page.join(href.trim()).ok()).unwrap_or(page))
}

/// The stylesheets and images of a page, fetched within a budget and keyed by absolute URL.
#[derive(Default)]
struct Resources {
    stylesheets: HashMap<String, String>,
    /// As data: URIs.
    images: HashMap<String, String>,
}

impl Resources {
    async fn fetch(fetcher: &Fetcher, source: &str, base: &url::Url) -> laravel::Result<Self> {
        let (stylesheets, images) = referenced(source, base)?;

        let mut resources = Self::default();
        let (mut count, mut total) = (0, 0);
        for (url, is_stylesheet) in stylesheets
            .into_iter()
            .map(|url| (url, true))
            .chain(images.into_iter().map(|url| (url, false)))
        {
            if count >= MAX_RESOURCES || total >= MAX_TOTAL_BYTES {
                break;
            }
            count += 1;
            // A resource that cannot be fetched stays a link...
            let Ok(fetched) = fetcher.get(&url, MAX_RESOURCE_BYTES).await else {
                continue;
            };
            if !fetched.is_success() || fetched.truncated || total + fetched.body.len() > MAX_TOTAL_BYTES {
                continue;
            }
            total += fetched.body.len();

            if is_stylesheet {
                let css = String::from_utf8_lossy(&fetched.body);
                resources
                    .stylesheets
                    .insert(url, absolutize_css(&css, &fetched.final_url));
            } else if fetched.media_type().starts_with("image/") {
                resources
                    .images
                    .insert(url, data_uri(&fetched.media_type(), &fetched.body));
            }
        }

        Ok(resources)
    }
}

/// The absolute URLs of the page's stylesheets and images, in document order, without repeats.
fn referenced(source: &str, base: &url::Url) -> laravel::Result<(Vec<String>, Vec<String>)> {
    let (mut stylesheets, mut images) = (Vec::new(), Vec::new());

    rewrite_str(
        source,
        RewriteStrSettings::new()
            .append_element_content_handler(element!("link[href]", |el| {
                if is_stylesheet(&el.get_attribute("rel").unwrap_or_default())
                    && let Some(url) = absolute(base, &el.get_attribute("href").unwrap_or_default())
                    && !stylesheets.contains(&url)
                {
                    stylesheets.push(url);
                }
                Ok(())
            }))
            .append_element_content_handler(element!("img[src]", |el| {
                let src = el.get_attribute("src").unwrap_or_default();
                if !src.trim().starts_with("data:")
                    && let Some(url) = absolute(base, &src)
                    && !images.contains(&url)
                {
                    images.push(url);
                }
                Ok(())
            })),
    )
    .map_err(|error| laravel::Error::msg(format!("the page could not be parsed: {error}")))?;

    Ok((stylesheets, images))
}

/// The page with scripts and event handlers removed, references made absolute, and the fetched
/// stylesheets and images inlined.
fn rewrite(source: &str, base: &url::Url, resources: &Resources, original_url: &str) -> laravel::Result<String> {
    let header = format!(
        "<meta charset=\"utf-8\"><!-- Basic capture of {} at {} -->",
        original_url.replace("--", "- -"),
        laravel::now().timestamp()
    );

    rewrite_str(
        source,
        RewriteStrSettings::new()
            .append_element_content_handler(element!("script, noscript, iframe, base, meta[charset]", |el| {
                el.remove();
                Ok(())
            }))
            .append_element_content_handler(element!("meta[http-equiv]", |el| {
                if el
                    .get_attribute("http-equiv")
                    .is_some_and(|value| value.eq_ignore_ascii_case("content-type"))
                {
                    el.remove();
                }
                Ok(())
            }))
            .append_element_content_handler(element!("head", |el| {
                el.prepend(&header, ContentType::Html);
                Ok(())
            }))
            .append_element_content_handler(element!("*", |el| {
                let handlers: Vec<String> = el
                    .attributes()
                    .iter()
                    .map(|attribute| attribute.name())
                    .filter(|name| name.len() > 2 && name.starts_with("on"))
                    .collect();
                for name in handlers {
                    el.remove_attribute(&name);
                }

                match el.tag_name().as_str() {
                    "link" => {
                        let rel = el.get_attribute("rel").unwrap_or_default().to_lowercase();
                        if rel
                            .split_whitespace()
                            .any(|token| matches!(token, "preload" | "modulepreload" | "prefetch"))
                        {
                            el.remove();
                            return Ok(());
                        }
                        let href = absolute(base, &el.get_attribute("href").unwrap_or_default());
                        if is_stylesheet(&rel)
                            && let Some(css) = href.as_ref().and_then(|url| resources.stylesheets.get(url))
                        {
                            let media = el
                                .get_attribute("media")
                                .map(|media| format!(" media=\"{}\"", media.replace('"', "&quot;")))
                                .unwrap_or_default();
                            el.replace(
                                &format!("<style{media}>{}</style>", css.replace("</style", "<\\/style")),
                                ContentType::Html,
                            );
                            return Ok(());
                        }
                    }
                    "img" => {
                        let src = absolute(base, &el.get_attribute("src").unwrap_or_default());
                        if let Some(data) = src.as_ref().and_then(|url| resources.images.get(url)) {
                            el.set_attribute("src", data)?;
                            el.remove_attribute("srcset");
                            return Ok(());
                        }
                    }
                    _ => {}
                }

                for name in ["href", "src"] {
                    let Some(value) = el.get_attribute(name) else {
                        continue;
                    };
                    let value = value.trim();
                    if value.to_lowercase().starts_with("javascript:") {
                        el.remove_attribute(name);
                    } else if !value.is_empty()
                        && !value.starts_with('#')
                        && !value.starts_with("data:")
                        && let Some(url) = absolute(base, value)
                    {
                        el.set_attribute(name, &url)?;
                    }
                }

                Ok(())
            })),
    )
    .map_err(|error| laravel::Error::msg(format!("the page could not be rewritten: {error}")))
}

fn is_stylesheet(rel: &str) -> bool {
    rel.to_lowercase().split_whitespace().any(|token| token == "stylesheet")
}

fn absolute(base: &url::Url, reference: &str) -> Option<String> {
    let reference = reference.trim();
    if reference.is_empty() || reference.to_lowercase().starts_with("javascript:") {
        return None;
    }

    base.join(reference).ok().map(|url| url.to_string())
}

/// Makes `url(...)` references absolute against the stylesheet's own URL, so they keep working
/// once the stylesheet is inlined in the page.
fn absolutize_css(css: &str, sheet_url: &str) -> String {
    let Ok(sheet) = url::Url::parse(sheet_url) else {
        return css.to_owned();
    };

    let mut out = String::with_capacity(css.len());
    let mut rest = css;
    while let Some(start) = rest.find("url(") {
        let (before, after) = rest.split_at(start + 4);
        out.push_str(before);
        let Some(end) = after.find(')') else {
            rest = after;
            break;
        };
        let reference = after[..end].trim().trim_matches(['"', '\'']);
        if reference.starts_with("data:") || reference.starts_with('#') {
            out.push_str(&after[..end]);
        } else {
            let resolved = sheet
                .join(reference)
                .map_or_else(|_| reference.to_owned(), |url| url.to_string());
            out.push('"');
            out.push_str(&resolved.replace('"', "%22"));
            out.push('"');
        }
        rest = &after[end..];
    }
    out.push_str(rest);

    out
}

fn data_uri(media_type: &str, contents: &[u8]) -> String {
    use std::fmt::Write;

    const ALPHABET: &[u8; 64] = b"ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789+/";
    let mut encoded = String::with_capacity(contents.len().div_ceil(3) * 4);
    for chunk in contents.chunks(3) {
        let bytes = [chunk[0], *chunk.get(1).unwrap_or(&0), *chunk.get(2).unwrap_or(&0)];
        let combined = u32::from(bytes[0]) << 16 | u32::from(bytes[1]) << 8 | u32::from(bytes[2]);
        for index in 0..4 {
            if index <= chunk.len() {
                encoded.push(ALPHABET[(combined >> (18 - index * 6) & 63) as usize] as char);
            } else {
                encoded.push('=');
            }
        }
    }

    let mut uri = String::with_capacity(encoded.len() + 32);
    let _ = write!(uri, "data:{media_type};base64,{encoded}");

    uri
}
