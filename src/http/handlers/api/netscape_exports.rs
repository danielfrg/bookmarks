use laravel::http::Download;

use crate::actions::netscape;

pub async fn show() -> laravel::Result<Download> {
    Ok(Download::new("bookmarks.html", netscape::export().await?))
}
