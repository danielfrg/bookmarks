use laravel::inertia::{self, Page, props};
use laravel::prelude::*;
use serde::{Deserialize, Serialize};

#[derive(Clone, Copy, Serialize, Deserialize, Enum)]
#[serde(rename_all = "snake_case")]
pub enum Filter {
    All,
    Unread,
}

#[derive(Clone, Copy, Serialize, Deserialize, Enum)]
#[serde(rename_all = "snake_case")]
pub enum Sort {
    AddedDesc,
    AddedAsc,
    TitleAsc,
    TitleDesc,
}

#[laravel::query]
#[derive(Serialize)]
pub struct ListFilters {
    #[default]
    q: String,
    #[default = Filter::All]
    filter: Filter,
    #[default = Sort::AddedDesc]
    sort: Sort,
    #[default = 1]
    #[validate(min_value(1))]
    page: u32,
}

pub async fn index(Query(filters): Query<ListFilters>) -> Page {
    inertia::render("Bookmarks/Index", props! { filters, bookmarks => [(); 0], total => 0 })
}
