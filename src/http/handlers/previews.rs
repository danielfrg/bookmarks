use laravel::config::Section;
use laravel::prelude::*;

use crate::config::bookmarks::Bookmarks;
use crate::services::images;

pub async fn show(config: Section<Bookmarks>, Params(name): Params<String>) -> laravel::Result<Response> {
    images::serve(&config.previews_dir(), &name).await
}
