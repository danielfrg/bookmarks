//! The Netscape bookmark file format, which browsers and other bookmark managers read and write.

use std::fmt::Write;

use ego_tree::iter::Edge;
use laravel::time::Timestamp;
use scraper::{Html, Node};

use crate::models::Bookmark;

/// Notes have no place in the format, so they travel inside the description between these.
const NOTES_OPEN: &str = "[bookmarks-notes]";
const NOTES_CLOSE: &str = "[/bookmarks-notes]";

/// One bookmark of a file.
#[derive(Debug, Default, PartialEq, Eq)]
pub struct Entry {
    pub url: String,
    pub title: String,
    pub description: String,
    pub notes: String,
    pub tags: Vec<String>,
    pub unread: bool,
    pub added: Option<Timestamp>,
    pub modified: Option<Timestamp>,
}

/// Every `<A>` of the file, in order. Real exports are not well-formed HTML, so this reads what
/// is there and never fails.
pub fn parse(html: &str) -> Vec<Entry> {
    let document = Html::parse_document(html);
    let mut entries = Vec::new();
    let mut current: Option<Entry> = None;
    let (mut in_link, mut in_description) = (false, false);

    for edge in document.tree.root().traverse() {
        match edge {
            Edge::Open(node) => match node.value() {
                Node::Element(element) => match element.name() {
                    "a" => {
                        entries.extend(current.take().map(finished));
                        current = Some(entry(element));
                        (in_link, in_description) = (true, false);
                    }
                    "dd" => (in_link, in_description) = (false, current.is_some()),
                    "dt" | "dl" | "h3" => {
                        entries.extend(current.take().map(finished));
                        (in_link, in_description) = (false, false);
                    }
                    _ => {}
                },
                Node::Text(text) => {
                    if let Some(entry) = &mut current {
                        if in_link {
                            entry.title.push_str(text);
                        } else if in_description {
                            entry.description.push_str(text);
                        }
                    }
                }
                _ => {}
            },
            Edge::Close(node) => {
                if let Node::Element(element) = node.value() {
                    match element.name() {
                        "a" => in_link = false,
                        "dl" => {
                            entries.extend(current.take().map(finished));
                            in_description = false;
                        }
                        _ => {}
                    }
                }
            }
        }
    }
    entries.extend(current.take().map(finished));

    entries
}

fn entry(link: &scraper::node::Element) -> Entry {
    Entry {
        url: link.attr("href").unwrap_or_default().trim().to_owned(),
        tags: link
            .attr("tags")
            .unwrap_or_default()
            .split(',')
            .map(str::trim)
            .filter(|tag| !tag.is_empty())
            .map(str::to_owned)
            .collect(),
        unread: link.attr("toread") == Some("1"),
        added: link.attr("add_date").and_then(unix_time),
        modified: link.attr("last_modified").and_then(unix_time),
        ..Default::default()
    }
}

fn finished(mut entry: Entry) -> Entry {
    entry.title = entry.title.trim().to_owned();

    let text = entry.description.trim();
    let (description, notes) = match text.split_once(NOTES_OPEN) {
        Some((description, rest)) => (
            description,
            rest.split_once(NOTES_CLOSE).map_or(rest, |(notes, _)| notes),
        ),
        None => (text, ""),
    };
    (entry.description, entry.notes) = (description.trim().to_owned(), notes.to_owned());

    entry
}

/// A Unix time in seconds; some exporters write milliseconds or microseconds instead.
fn unix_time(value: &str) -> Option<Timestamp> {
    let seconds = match value.trim().parse::<i64>().ok()? {
        ..=0 => return None,
        micros @ 1_000_000_000_000_000.. => micros / 1_000_000,
        millis @ 100_000_000_000.. => millis / 1_000,
        seconds => seconds,
    };

    Timestamp::from_second(seconds).ok()
}

/// The bookmarks (with their tags loaded) as a Netscape file.
pub fn render(bookmarks: &[Bookmark]) -> String {
    let mut out = String::from(
        "<!DOCTYPE NETSCAPE-Bookmark-file-1>\n\
         <META HTTP-EQUIV=\"Content-Type\" CONTENT=\"text/html; charset=UTF-8\">\n\
         <TITLE>Bookmarks</TITLE>\n\
         <H1>Bookmarks</H1>\n\
         <DL><p>\n",
    );

    for bookmark in bookmarks {
        let title = match bookmark.title.as_str() {
            "" => &bookmark.url,
            title => title,
        };
        let tags: Vec<String> = bookmark.tags.iter().map(|tag| escape(&tag.name)).collect();
        let _ = writeln!(
            out,
            "<DT><A HREF=\"{}\" ADD_DATE=\"{}\" LAST_MODIFIED=\"{}\" PRIVATE=\"1\" TOREAD=\"{}\" TAGS=\"{}\">{}</A>",
            escape(&bookmark.url),
            bookmark.created_at.as_second(),
            bookmark.updated_at.as_second(),
            u8::from(bookmark.unread),
            tags.join(","),
            escape(title),
        );

        let mut description = escape(&bookmark.description);
        if !bookmark.notes.is_empty() {
            description = format!("{description}{NOTES_OPEN}{}{NOTES_CLOSE}", escape(&bookmark.notes));
        }
        if !description.is_empty() {
            let _ = writeln!(out, "<DD>{description}");
        }
    }
    out.push_str("</DL><p>\n");

    out
}

fn escape(text: &str) -> String {
    text.replace('&', "&amp;")
        .replace('<', "&lt;")
        .replace('>', "&gt;")
        .replace('"', "&quot;")
        .replace('\'', "&#39;")
}
