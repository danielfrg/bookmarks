//! The search query language: words, "quoted phrases" (single or double quotes, backslash
//! escapes), #tag, !keyword, case-insensitive and/or/not, parentheses, and an implicit AND between
//! adjacent operands. Precedence is NOT > AND > OR; AND and OR are left-associative.

mod lexer;
mod parser;

use std::fmt;

pub use parser::parse;

/// The longest accepted query, in characters.
pub const MAX_QUERY_LENGTH: usize = 1024;

#[derive(Clone, Debug, PartialEq, Eq)]
pub enum Expr {
    /// A free-text word, or a quoted phrase. The text keeps its original case.
    Term {
        text: String,
        phrase: bool,
    },
    /// A tag by name, lower-cased, without the "#".
    Tag(String),
    /// A special keyword such as "unread", lower-cased, without the "!".
    Keyword(String),
    Not(Box<Expr>),
    And(Box<Expr>, Box<Expr>),
    Or(Box<Expr>, Box<Expr>),
}

impl Expr {
    /// Joins the expressions that exist with AND, left to right. `None` when there are none.
    pub fn and_all(parts: impl IntoIterator<Item = Option<Expr>>) -> Option<Expr> {
        parts
            .into_iter()
            .flatten()
            .reduce(|left, right| Expr::And(Box::new(left), Box::new(right)))
    }
}

/// The canonical, fully parenthesised form: `(and a (or #b !unread))`, phrases quoted.
impl fmt::Display for Expr {
    fn fmt(&self, f: &mut fmt::Formatter<'_>) -> fmt::Result {
        match self {
            Self::Term { text, phrase: true } => write!(f, "{text:?}"),
            Self::Term { text, phrase: false } => write!(f, "{text}"),
            Self::Tag(name) => write!(f, "#{name}"),
            Self::Keyword(name) => write!(f, "!{name}"),
            Self::Not(inner) => write!(f, "(not {inner})"),
            Self::And(left, right) => write!(f, "(and {left} {right})"),
            Self::Or(left, right) => write!(f, "(or {left} {right})"),
        }
    }
}

/// A malformed query. The position is a character offset in the whitespace-trimmed query.
#[derive(Clone, Debug, PartialEq, Eq, thiserror::Error)]
#[error("{message} at position {position}")]
pub struct SyntaxError {
    pub message: String,
    pub position: usize,
}
