//! A page's descriptive metadata, read from its `<head>`.

use scraper::{Html, Selector};
use serde::{Deserialize, Serialize};

use crate::services::fetch::Fetcher;

const MAX_PAGE_BYTES: usize = 5 << 20;

#[derive(Clone, Debug, Default, PartialEq, Eq, Serialize, Deserialize)]
pub struct Metadata {
    pub title: String,
    pub description: String,
    pub preview_image_url: String,
}

/// Fetches `url` and reads its metadata. A status outside 2xx is an error.
pub async fn fetch(fetcher: &Fetcher, url: &str) -> laravel::Result<Metadata> {
    let page = fetcher.get(url, MAX_PAGE_BYTES).await?;
    if !page.is_success() {
        return Err(laravel::Error::msg(format!(
            "the page answered with status {}",
            page.status
        )));
    }

    Ok(parse(&String::from_utf8_lossy(&page.body), &page.final_url))
}

/// The title, the description (`description`, else `og:description`) and the preview image
/// (`og:image`, made absolute against `base_url`).
pub fn parse(html: &str, base_url: &str) -> Metadata {
    let document = Html::parse_document(html);
    let title = Selector::parse("head title").expect("a valid selector");
    let meta = Selector::parse("head meta").expect("a valid selector");

    let mut metadata = Metadata {
        title: document
            .select(&title)
            .next()
            .map(|element| {
                element
                    .text()
                    .collect::<String>()
                    .split_whitespace()
                    .collect::<Vec<_>>()
                    .join(" ")
            })
            .unwrap_or_default(),
        ..Default::default()
    };

    let mut og_description = String::new();
    for element in document.select(&meta) {
        let attribute = |name: &str| element.value().attr(name).unwrap_or_default().trim();
        let name = attribute("name").to_lowercase();
        let property = attribute("property").to_lowercase();
        let content = attribute("content");

        if name == "description" && metadata.description.is_empty() {
            metadata.description = content.to_owned();
        } else if (property == "og:description" || name == "og:description") && og_description.is_empty() {
            og_description = content.to_owned();
        } else if (property == "og:image" || name == "og:image")
            && metadata.preview_image_url.is_empty()
            && !content.is_empty()
        {
            metadata.preview_image_url = absolute(base_url, content);
        }
    }
    if metadata.description.is_empty() {
        metadata.description = og_description;
    }

    metadata
}

fn absolute(base_url: &str, reference: &str) -> String {
    url::Url::parse(base_url)
        .and_then(|base| base.join(reference))
        .map_or_else(|_| reference.to_owned(), |url| url.to_string())
}
