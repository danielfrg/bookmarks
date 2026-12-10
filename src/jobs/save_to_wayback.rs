use laravel::container::Inject;
use laravel::db;
use laravel::queue::{Attempt, Queueable, job};

use crate::models::Bookmark;
use crate::services::fetch::{BlockedAddress, Fetcher};

const WAYBACK: &str = "https://web.archive.org";

/// Asks the Wayback Machine to save the bookmark's page, and remembers the snapshot's address.
#[derive(Queueable)]
pub struct SaveToWayback {
    pub bookmark_id: i64,
}

#[job(tries = 3, backoff = [1.minutes(), 5.minutes()], timeout = 2.minutes())]
impl SaveToWayback {
    async fn handle(self, fetcher: Inject<Fetcher>, attempt: &Attempt) -> laravel::Result<()> {
        let Some(bookmark) = Bookmark::find(self.bookmark_id).await? else {
            return Ok(());
        };

        let saved = match fetcher.get(&format!("{WAYBACK}/save/{}", bookmark.url), 1 << 20).await {
            Ok(saved) => saved,
            Err(error) if error.is::<BlockedAddress>() => {
                attempt.fail(error);
                return Ok(());
            }
            Err(error) => return Err(error),
        };
        if !saved.is_success() {
            return Err(laravel::Error::msg(format!(
                "the Wayback Machine answered {}",
                saved.status
            )));
        }

        // A save normally ends on the snapshot; when it does not, the snapshot nearest to when
        // the bookmark was added is the one...
        let snapshot = if saved.final_url.contains("/web/") {
            saved.final_url
        } else {
            let added = bookmark.created_at.strftime("%Y%m%d%H%M%S");
            format!("{WAYBACK}/web/{added}/{}", bookmark.url)
        };

        let id = bookmark.id;
        db::query!("UPDATE bookmarks SET web_archive_url = {snapshot} WHERE id = {id}")
            .update()
            .await?;

        Ok(())
    }
}
