use laravel::db;

use crate::actions::bookmarks::{self, Changes};
use crate::models::{Bookmark, Tag};
use crate::services::search::Search;

/// What to do to each selected bookmark.
pub enum Action {
    MarkRead,
    MarkUnread,
    /// Add these (normalized) tags.
    Tag(Vec<String>),
    /// Remove these (normalized) tags.
    Untag(Vec<String>),
    Delete,
}

/// Which bookmarks: the listed ones, or everything a search matches.
pub enum Selection {
    Ids(Vec<i64>),
    Matching(Search),
}

/// Applies `action` to the selection and returns how many bookmarks it affected. Ids that do not
/// exist are skipped.
pub async fn run(selection: Selection, action: Action) -> laravel::Result<u64> {
    db::transaction(async |_| {
        // Collected before any change, so the action cannot disturb the selection...
        let ids = match &selection {
            Selection::Ids(ids) => ids.clone(),
            Selection::Matching(search) => search.ids().await?,
        };

        let mut affected = 0;
        for id in ids {
            let Some(bookmark) = Bookmark::query().with(Bookmark::tags).find(id).await? else {
                continue;
            };
            apply(bookmark, &action).await?;
            affected += 1;
        }

        Ok(affected)
    })
    .await
}

async fn apply(bookmark: Bookmark, action: &Action) -> laravel::Result<()> {
    let changes = match action {
        Action::Delete => return bookmarks::delete(bookmark).await,
        Action::MarkRead => Changes {
            unread: Some(false),
            ..Default::default()
        },
        Action::MarkUnread => Changes {
            unread: Some(true),
            ..Default::default()
        },
        Action::Tag(added) => Changes {
            tags: Some(tag_names(&bookmark).chain(added.iter().cloned()).collect()),
            ..Default::default()
        },
        Action::Untag(removed) => Changes {
            tags: Some(tag_names(&bookmark).filter(|name| !removed.contains(name)).collect()),
            ..Default::default()
        },
    };

    bookmarks::update(bookmark, None, changes).await?;

    Ok(())
}

fn tag_names(bookmark: &Bookmark) -> impl Iterator<Item = String> + '_ {
    bookmark.tags.iter().map(|tag: &Tag| tag.name.clone())
}
