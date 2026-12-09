use laravel::head::{self, Head};
use laravel::inertia::{self, Page, props};

pub async fn index() -> Page {
    head::merge(Head::new().title("Tags"));

    inertia::render("Tags/Index", props! { tags => [(); 0] })
}
