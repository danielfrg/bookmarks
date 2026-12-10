use laravel::db::Json;
use laravel::model::model;
use laravel::prelude::*;
use laravel::time::Timestamp;
use serde::{Deserialize, Serialize};

use crate::support::query::{self, Expr, SyntaxError};

#[derive(Clone, Copy, Debug, Default, PartialEq, Eq, Serialize, Deserialize, Enum)]
#[serde(rename_all = "snake_case")]
pub enum FilterUnread {
    #[default]
    Off,
    Yes,
    No,
}

/// A search with tag rules, saved under a name.
#[model]
pub struct SavedSearch {
    pub id: i64,
    pub name: String,
    /// The search text, in the query language.
    pub search: String,
    pub any_tags: Json<Vec<String>>,
    pub all_tags: Json<Vec<String>>,
    pub excluded_tags: Json<Vec<String>>,
    pub filter_unread: FilterUnread,
    pub sort_order: i64,
    pub created_at: Timestamp,
    pub updated_at: Timestamp,
}

impl SavedSearch {
    /// Its search AND (any of `any_tags`) AND each of `all_tags` AND NOT each of `excluded_tags`
    /// AND its unread filter. `None` when it has no rules at all.
    pub fn expr(&self) -> Result<Option<Expr>, SyntaxError> {
        let any = self
            .any_tags
            .iter()
            .map(|name| Expr::Tag(name.clone()))
            .reduce(|left, right| Expr::Or(Box::new(left), Box::new(right)));
        let unread = Expr::Keyword("unread".to_owned());

        let mut parts = vec![query::parse(&self.search)?, any];
        parts.extend(self.all_tags.iter().map(|name| Some(Expr::Tag(name.clone()))));
        parts.extend(
            self.excluded_tags
                .iter()
                .map(|name| Some(Expr::Not(Box::new(Expr::Tag(name.clone()))))),
        );
        parts.push(match self.filter_unread {
            FilterUnread::Off => None,
            FilterUnread::Yes => Some(unread),
            FilterUnread::No => Some(Expr::Not(Box::new(unread))),
        });

        Ok(Expr::and_all(parts))
    }
}
