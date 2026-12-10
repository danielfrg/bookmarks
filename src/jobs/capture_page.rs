use laravel::container::Inject;
use laravel::queue::{Attempt, Queueable, job};

use crate::actions::archives::{self, NewArchive, TooLarge};
use crate::models::{Bookmark, Source};
use crate::services::capture::{self, CaptureError};
use crate::services::fetch::{BlockedAddress, Fetcher};

/// Saves a basic capture of the bookmark's page as a `server` archive.
#[derive(Queueable)]
pub struct CapturePage {
    pub bookmark_id: i64,
}

#[job(tries = 3, backoff = [30.seconds(), 1.minutes()], timeout = 5.minutes())]
impl CapturePage {
    async fn handle(self, fetcher: Inject<Fetcher>, attempt: &Attempt) -> laravel::Result<()> {
        let Some(bookmark) = Bookmark::find(self.bookmark_id).await? else {
            return Ok(());
        };

        let captured = match capture::capture(&fetcher, &bookmark.url).await {
            Ok(captured) => captured,
            Err(error) if is_permanent(&error) => {
                attempt.fail(error);
                return Ok(());
            }
            Err(error) => return Err(error),
        };

        let added = archives::add(
            &bookmark,
            NewArchive {
                source: Source::Server,
                content_type: captured.content_type.to_owned(),
                display_name: "Basic capture".to_owned(),
                contents: captured.body,
            },
        )
        .await;

        match added {
            Ok(_) => Ok(()),
            Err(error) if error.is::<TooLarge>() => {
                attempt.fail(error);
                Ok(())
            }
            Err(error) => Err(error),
        }
    }
}

/// Errors that trying again will not fix.
fn is_permanent(error: &laravel::Error) -> bool {
    error.is::<BlockedAddress>()
        || error
            .downcast_ref::<CaptureError>()
            .is_some_and(CaptureError::is_permanent)
}
