use laravel::head::{self, Head};
use laravel::inertia::{self, Page, props};

pub async fn index() -> Page {
    head::merge(Head::new().title("Saved searches"));

    inertia::render("SavedSearches/Index", props! { saved_searches => [(); 0] })
}
