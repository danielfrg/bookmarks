use laravel::inertia;
use laravel::prelude::*;
use laravel::validation::invalid;

use crate::actions::bulk::{self, Selection};
use crate::http::handlers::bookmarks::{ListQuery, Listed};
use crate::http::requests::{BulkSelectionInput, bulk_selection};

pub async fn store(
    Query(query): Query<ListQuery>,
    Valid(input): Valid<BulkSelectionInput>,
) -> laravel::Result<Redirect> {
    let action = input.action.with_tags(input.tags)?;
    let selection = if input.all_matching.unwrap_or(false) {
        let Listed::Search(Ok(search)) = query.search().await? else {
            invalid!(query => "The search could not be read.");
        };

        bulk_selection(search, input.action, query.has_saved_search())?
    } else {
        Selection::Ids(input.ids.unwrap_or_default())
    };

    let affected = bulk::run(selection, action).await?;

    let noun = if affected == 1 { "bookmark" } else { "bookmarks" };
    inertia::flash("notice", format!("Updated {affected} {noun}"))?;

    Ok(query.without_dialog().redirect())
}
