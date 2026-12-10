use laravel::db;
use laravel::model::update;

use crate::models::{Bookmark, Tag};
use crate::services::search;

/// Renames `tag` to `name`, a single normalized name. When a tag with that name exists, this tag's
/// bookmarks move to it and this tag is deleted. Returns the tag that now carries the name.
pub async fn rename(tag: Tag, name: &str) -> laravel::Result<Tag> {
    if tag.name == name {
        return Ok(tag);
    }

    db::transaction(async |_| {
        let tagged = bookmark_ids(&tag).await?;

        let renamed = match Tag::first_where(Tag::name.eq(name)).await? {
            Some(existing) => merge(tag, existing).await?,
            None => {
                let mut tag = tag;
                update!(tag { name }).await?;
                tag
            }
        };
        reindex(tagged).await?;

        Ok(renamed)
    })
    .await
}

/// Deletes `tag` and removes it from every bookmark.
pub async fn delete(tag: Tag) -> laravel::Result<()> {
    db::transaction(async |_| {
        let tagged = bookmark_ids(&tag).await?;
        tag.delete().await?;

        reindex(tagged).await
    })
    .await
}

async fn merge(from: Tag, into: Tag) -> laravel::Result<Tag> {
    let already_linked = bookmark_ids(&into).await?;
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

async fn bookmark_ids(tag: &Tag) -> laravel::Result<Vec<i64>> {
    tag.bookmarks().query().pluck(Bookmark::id).await
}

async fn reindex(bookmark_ids: Vec<i64>) -> laravel::Result<()> {
    for id in bookmark_ids {
        search::index(id).await?;
    }

    Ok(())
}
