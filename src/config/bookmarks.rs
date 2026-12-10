use std::path::PathBuf;

use laravel::config::Section;

/// The app's own settings.
#[derive(Debug, Clone, Section)]
pub struct Bookmarks {
    /// Where archives, favicons and preview images are kept.
    #[env("BOOKMARKS_DATA_DIR", default = "storage/app/data")]
    pub data_dir: String,

    /// The largest archive accepted, uncompressed, in megabytes.
    #[env("BOOKMARKS_MAX_UPLOAD_MB", default = 100)]
    pub max_upload_mb: u64,

    /// Favicon URL template containing `{url}`; empty turns favicons off.
    #[env(
        "BOOKMARKS_FAVICON_PROVIDER",
        default = "https://t1.gstatic.com/faviconV2?client=SOCIAL&type=FAVICON&fallback_opts=TYPE,SIZE,URL&url={url}&size=32"
    )]
    pub favicon_provider: String,

    /// Lets the server fetch private and loopback addresses. Off outside development.
    #[env("BOOKMARKS_ALLOW_PRIVATE_FETCH", default = false)]
    pub allow_private_fetch: bool,
}

impl Bookmarks {
    pub fn archives_dir(&self) -> PathBuf {
        PathBuf::from(&self.data_dir).join("archives")
    }

    pub fn favicons_dir(&self) -> PathBuf {
        PathBuf::from(&self.data_dir).join("favicons")
    }

    pub fn previews_dir(&self) -> PathBuf {
        PathBuf::from(&self.data_dir).join("previews")
    }

    pub const fn max_upload_bytes(&self) -> u64 {
        self.max_upload_mb * 1024 * 1024
    }
}
