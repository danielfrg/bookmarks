use laravel::db::seeder;

use crate::models::{Bookmark, Tag};
use crate::services::search;

#[seeder(default, without_events)]
pub async fn database() -> laravel::Result<()> {
    let tags = Tag::factory().count(8).create().await?;

    for index in 0..30 {
        let count = 1 + index % 3;
        let picked: Vec<&Tag> = (0..count)
            .map(|offset| &tags[(index + offset * 3) % tags.len()])
            .collect();

        Bookmark::factory().has(Bookmark::tags, picked).create().await?;
    }

    search::rebuild().await
}
