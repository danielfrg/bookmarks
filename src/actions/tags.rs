use laravel::db;
use laravel::model::update;

use crate::models::{Bookmark, Tag};

/// Renames `tag` to `name`, a single normalized name. When a tag with that name exists, this tag's
/// bookmarks move to it and this tag is deleted. Returns the tag that now carries the name.
pub async fn rename(tag: Tag, name: &str) -> laravel::Result<Tag> {
    if tag.name == name {
        return Ok(tag);
    }

    db::transaction(async |_| match Tag::first_where(Tag::name.eq(name)).await? {
        Some(existing) => merge(tag, existing).await,
        None => {
            let mut tag = tag;
            update!(tag { name }).await?;

            Ok(tag)
        }
    })
    .await
}

async fn merge(from: Tag, into: Tag) -> laravel::Result<Tag> {
    let already_linked: Vec<i64> = into.bookmarks().query().pluck(Bookmark::id).await?;
    let to_move: Vec<i64> = from
        .bookmarks()
        .query()
        .filter(Bookmark::id.is_not_in(already_linked))
        .pluck(Bookmark::id)
        .await?;

    into.bookmarks().attach(to_move).await?;
    from.delete().await?;

    Ok(into)
}
