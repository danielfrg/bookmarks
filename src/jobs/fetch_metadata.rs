use laravel::config::Section;
use laravel::container::Inject;
use laravel::db;
use laravel::queue::{Attempt, Queueable, job};

use crate::config::bookmarks::Bookmarks;
use crate::models::{Bookmark, Settings};
use crate::services::fetch::{BlockedAddress, Fetcher};
use crate::services::{images, metadata, search};

/// Fills an empty title and description from the page, then downloads its favicon and preview
/// image. A background job is not an edit: the bookmark's modified time is left alone.
#[derive(Queueable)]
pub struct FetchMetadata {
    pub bookmark_id: i64,
}

#[job(tries = 3, backoff = [30.seconds(), 1.minutes()])]
impl FetchMetadata {
    async fn handle(
        self,
        fetcher: Inject<Fetcher>,
        config: Section<Bookmarks>,
        attempt: &Attempt,
    ) -> laravel::Result<()> {
        // Deleted since it was queued: nothing to do.
        let Some(bookmark) = Bookmark::find(self.bookmark_id).await? else {
            return Ok(());
        };

        let page = match metadata::fetch(&fetcher, &bookmark.url).await {
            Ok(page) => page,
            Err(error) if error.is::<BlockedAddress>() => {
                attempt.fail(error);
                return Ok(());
            }
            Err(error) => return Err(error),
        };

        // A background job is not an edit, so these writes go around the model: it would refresh
        // the modified time...
        let id = bookmark.id;
        let title = if bookmark.title.is_empty() {
            page.title
        } else {
            bookmark.title.clone()
        };
        let description = if bookmark.description.is_empty() {
            page.description
        } else {
            bookmark.description.clone()
        };
        db::query!("UPDATE bookmarks SET title = {title}, description = {description} WHERE id = {id}")
            .update()
            .await?;
        search::index(id).await?;

        // The images are extras: a failure is logged, and the job is still done.
        let settings = Settings::current().await?;
        let favicon = match config.favicon_provider.as_str() {
            "" => None,
            _ if !settings.favicons_enabled => None,
            provider => images::download_favicon(&fetcher, provider, &bookmark.url, &config.favicons_dir())
                .await
                .inspect_err(|error| tracing::warn!(bookmark = bookmark.id, %error, "favicon not downloaded"))
                .ok(),
        };
        let preview = match page.preview_image_url.as_str() {
            "" => None,
            _ if !settings.previews_enabled => None,
            image => images::download_preview(&fetcher, image, &config.previews_dir())
                .await
                .inspect_err(|error| tracing::warn!(bookmark = bookmark.id, %error, "preview not downloaded"))
                .ok(),
        };

        let old_preview = bookmark.preview_file.clone();
        let favicon = favicon.or(bookmark.favicon_file.clone());
        let preview = preview.or(old_preview.clone());
        db::query!("UPDATE bookmarks SET favicon_file = {favicon}, preview_file = {preview} WHERE id = {id}")
            .update()
            .await?;

        if let Some(old) = old_preview.filter(|old| Some(old) != preview.as_ref()) {
            remove_preview_if_unused(&old, &config).await?;
        }

        Ok(())
    }
}

/// Preview files are shared by bookmarks with the same image; one is deleted with its last user.
pub async fn remove_preview_if_unused(name: &str, config: &Bookmarks) -> laravel::Result<()> {
    let still_used = Bookmark::query()
        .filter(Bookmark::preview_file.eq(name))
        .exists()
        .await?;
    if !still_used {
        images::remove(&config.previews_dir(), name).await;
    }

    Ok(())
}
