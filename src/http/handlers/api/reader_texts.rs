use laravel::prelude::*;
use laravel::time::Timestamp;
use laravel::validation::invalid;
use serde::Serialize;

use crate::models::{Bookmark, ReaderStatus, ReaderText};
use crate::services::reader;

#[laravel::query]
pub struct PageQuery {
    #[default = 0]
    offset: usize,
    #[default = 0]
    max_chars: usize,
}

/// One page of a bookmark's reader text. Offsets and lengths count characters.
#[derive(Serialize)]
pub struct ReaderPage {
    status: ReaderStatus,
    error: String,
    markdown: String,
    offset: usize,
    total_chars: usize,
    next_offset: Option<usize>,
    word_count: i64,
    extracted_at: Option<Timestamp>,
}

pub async fn show(bookmark: Bookmark, Query(query): Query<PageQuery>) -> laravel::Result<Json<ReaderPage>> {
    let text = ReaderText::first_where(ReaderText::bookmark_id.eq(bookmark.id)).await?;
    let markdown = text.as_ref().map(|text| text.markdown.as_str()).unwrap_or_default();

    let Some(page) = reader::page(markdown, query.offset, query.max_chars) else {
        invalid!(offset => "The offset field is past the end of the text.");
    };

    Ok(Json(ReaderPage {
        status: text.as_ref().map_or(ReaderStatus::None, |text| text.status),
        error: text.as_ref().map(|text| text.error.clone()).unwrap_or_default(),
        markdown: page.markdown,
        offset: query.offset,
        total_chars: page.total_chars,
        next_offset: page.next_offset,
        word_count: text.as_ref().map_or(0, |text| text.word_count),
        extracted_at: text.map(|text| text.extracted_at),
    }))
}
