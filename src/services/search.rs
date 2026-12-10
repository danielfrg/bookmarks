//! Full-text search over bookmarks. Nothing outside this module knows how the index is stored.

use std::collections::HashMap;

use laravel::db::{self, Condition};
use laravel::model::Relation;

use crate::models::{Archive, Bookmark, Sort, Source, Tag};
use crate::support::query::{self, Expr, MAX_QUERY_LENGTH};

/// Rewrites the index row of a bookmark from its current fields, tag names and reader text. Call it in the
/// same transaction as the write that changed them.
pub async fn index(bookmark_id: i64) -> laravel::Result<()> {
    remove(bookmark_id).await?;

    db::query!(
        "INSERT INTO bookmarks_fts (rowid, title, description, notes, url, tags, reader)
         SELECT b.id, b.title, b.description, b.notes, b.url,
            COALESCE((SELECT group_concat(t.name, ' ') FROM tags t
                JOIN bookmark_tag bt ON bt.tag_id = t.id WHERE bt.bookmark_id = b.id), ''),
            COALESCE((SELECT r.markdown FROM reader_texts r WHERE r.bookmark_id = b.id), '')
         FROM bookmarks b WHERE b.id = {bookmark_id}"
    )
    .insert()
    .await?;

    Ok(())
}

pub async fn remove(bookmark_id: i64) -> laravel::Result<()> {
    db::query!("DELETE FROM bookmarks_fts WHERE rowid = {bookmark_id}")
        .delete()
        .await?;

    Ok(())
}

/// Rebuilds the whole index, for rows that were not written through the actions.
pub async fn rebuild() -> laravel::Result<()> {
    db::transaction(async |_| {
        db::query!("DELETE FROM bookmarks_fts").delete().await?;

        for id in Bookmark::query().pluck(Bookmark::id).await? {
            index(id).await?;
        }

        Ok(())
    })
    .await
}

/// Parses the text of a search box. The error is a message for whoever typed the query.
pub fn parse(query: &str) -> Result<Option<Expr>, String> {
    if query.chars().count() > MAX_QUERY_LENGTH {
        return Err(format!("The search is longer than {MAX_QUERY_LENGTH} characters."));
    }

    query::parse(query).map_err(|error| format!("The search is not valid: {error}."))
}

#[derive(Clone)]
pub struct Search {
    pub expr: Option<Expr>,
    pub unread: Option<bool>,
    pub sort: Sort,
    /// Ask for a highlighted excerpt with each hit.
    pub snippets: bool,
}

pub struct Hit {
    /// With its tags and archives loaded.
    pub bookmark: Bookmark,
    /// Empty unless snippets were asked for and the query has text every hit must match.
    pub snippet: String,
}

impl Search {
    pub async fn count(&self) -> laravel::Result<u64> {
        self.matching().count().await
    }

    pub async fn hits(&self, limit: u64, offset: u64) -> laravel::Result<Vec<Hit>> {
        let rank = self.expr.as_ref().map(required_text).unwrap_or_default();

        let mut query = self.matching();
        if self.sort == Sort::Relevance && !rank.is_empty() {
            query = query.order_by(db::raw!(
                "(SELECT bm25(bookmarks_fts, 10, 5, 5, 2, 8, 1) FROM bookmarks_fts
                  WHERE bookmarks_fts MATCH {rank} AND rowid = bookmarks.id)"
            ));
        }
        let bookmarks = Bookmark::detailed(Bookmark::sorted(query, self.sort))
            .limit(limit)
            .offset(offset)
            .get()
            .await?;

        let mut snippets = if self.snippets && !rank.is_empty() {
            snippets_for(&rank, bookmarks.iter().map(|bookmark| bookmark.id).collect()).await?
        } else {
            HashMap::new()
        };

        Ok(bookmarks
            .into_iter()
            .map(|bookmark| Hit {
                snippet: snippets.remove(&bookmark.id).unwrap_or_default(),
                bookmark,
            })
            .collect())
    }

    /// The id of every match, in no particular order.
    pub async fn ids(&self) -> laravel::Result<Vec<i64>> {
        self.matching().pluck(Bookmark::id).await
    }

    fn matching(&self) -> db::Builder<Bookmark> {
        Bookmark::query()
            .filter(self.expr.as_ref().map(condition))
            .filter(self.unread.map(|unread| Bookmark::unread.eq(unread)))
    }
}

fn condition(expr: &Expr) -> Condition {
    match expr {
        Expr::Term { text, phrase } => match fts_match(text, *phrase) {
            Some(matcher) => {
                db::raw!("bookmarks.id IN (SELECT rowid FROM bookmarks_fts WHERE bookmarks_fts MATCH {matcher})").into()
            }
            None => everything(),
        },
        Expr::Tag(name) => Bookmark::tags.exists_where(Tag::name.eq(name.as_str())),
        Expr::Keyword(name) => match name.as_str() {
            "unread" => Bookmark::unread.eq(true),
            "untagged" => !Bookmark::tags.exists(),
            "basic" => {
                Bookmark::archives.exists() & !Bookmark::archives.exists_where(Archive::source.ne(Source::Server))
            }
            "noarchive" => !Bookmark::archives.exists(),
            _ => everything(),
        },
        Expr::Not(inner) => !condition(inner),
        Expr::And(left, right) => condition(left) & condition(right),
        Expr::Or(left, right) => condition(left) | condition(right),
    }
}

fn everything() -> Condition {
    db::raw!("1 = 1").into()
}

/// A safe FTS5 MATCH expression: every token is double-quoted, so no user input is read as FTS
/// syntax. The last word of a non-phrase term matches as a prefix. `None` when there are no tokens.
fn fts_match(text: &str, phrase: bool) -> Option<String> {
    let tokens: Vec<&str> = text
        .split(|c: char| !c.is_alphanumeric())
        .filter(|token| !token.is_empty())
        .collect();
    if tokens.is_empty() {
        return None;
    }
    if phrase {
        return Some(format!("\"{}\"", tokens.join(" ")));
    }

    let quoted: Vec<String> = tokens.iter().map(|token| format!("\"{token}\"")).collect();

    Some(format!("{}*", quoted.join(" ")))
}

/// The MATCH expression of the text every result must contain (the top-level AND chain only), so
/// ranking and snippets by it never change which rows match.
fn required_text(expr: &Expr) -> String {
    fn collect(expr: &Expr, parts: &mut Vec<String>) {
        match expr {
            Expr::Term { text, phrase } => parts.extend(fts_match(text, *phrase)),
            Expr::And(left, right) => {
                collect(left, parts);
                collect(right, parts);
            }
            _ => {}
        }
    }

    let mut parts = Vec::new();
    collect(expr, &mut parts);

    parts.join(" ")
}

#[derive(db::FromRow)]
struct Snippet {
    id: i64,
    snippet: String,
}

async fn snippets_for(rank: &str, ids: Vec<i64>) -> laravel::Result<HashMap<i64, String>> {
    if ids.is_empty() {
        return Ok(HashMap::new());
    }

    let rows = db::query!(
        "SELECT rowid AS id, snippet(bookmarks_fts, -1, '**', '**', '…', 24) AS snippet
         FROM bookmarks_fts WHERE bookmarks_fts MATCH {rank} AND rowid IN ({...ids})"
    )
    .select_as::<Snippet>()
    .await?;

    Ok(rows.into_iter().map(|row| (row.id, row.snippet)).collect())
}
