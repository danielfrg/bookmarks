use laravel::db::{self, Json};
use laravel::model::{create, update};

use crate::models::{FilterUnread, SavedSearch, Tag};

/// The editable part of a saved search.
pub struct Attributes {
    pub name: String,
    pub search: String,
    pub any_tags: Vec<String>,
    pub all_tags: Vec<String>,
    pub excluded_tags: Vec<String>,
    pub filter_unread: FilterUnread,
}

/// Creates a saved search at the end of the list.
pub async fn create(attributes: Attributes) -> laravel::Result<SavedSearch> {
    let last: Option<i64> = SavedSearch::query().max(SavedSearch::sort_order).await?;

    create!(SavedSearch {
        name: attributes.name,
        search: attributes.search,
        any_tags: tags(attributes.any_tags),
        all_tags: tags(attributes.all_tags),
        excluded_tags: tags(attributes.excluded_tags),
        filter_unread: attributes.filter_unread,
        sort_order: last.unwrap_or(0) + 1,
    })
    .await
}

/// Replaces the editable fields of `saved_search`; its place in the list is kept.
pub async fn update(mut saved_search: SavedSearch, attributes: Attributes) -> laravel::Result<SavedSearch> {
    update!(saved_search {
        name: attributes.name,
        search: attributes.search,
        any_tags: tags(attributes.any_tags),
        all_tags: tags(attributes.all_tags),
        excluded_tags: tags(attributes.excluded_tags),
        filter_unread: attributes.filter_unread,
    })
    .await?;

    Ok(saved_search)
}

/// Puts the listed saved searches in this order. An id that does not exist is a 404.
pub async fn reorder(ids: &[i64]) -> laravel::Result<()> {
    db::transaction(async |_| {
        for (position, id) in ids.iter().enumerate() {
            let mut saved_search = SavedSearch::find_or_fail(*id).await?;
            update!(saved_search {
                sort_order: position as i64 + 1
            })
            .await?;
        }

        Ok(())
    })
    .await
}

fn tags(names: Vec<String>) -> Json<Vec<String>> {
    Json(Tag::normalize_names(names))
}
