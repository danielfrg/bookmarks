use laravel::head::{self, Head};
use laravel::inertia::{self, Page, props};
use laravel::prelude::*;
use serde::{Deserialize, Serialize};

#[derive(Clone, Copy, Serialize, Deserialize)]
#[serde(rename_all = "kebab-case")]
pub enum Section {
    General,
    Metadata,
    AutoTagging,
    ImportExport,
    Api,
}

pub async fn show(Params(section): Params<Section>) -> Page {
    head::merge(Head::new().title("Settings"));

    inertia::render("Settings/Show", props! { section })
}
