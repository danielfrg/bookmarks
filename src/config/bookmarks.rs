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

    /// Other hostnames the app is reached at besides the one in `APP_URL`, separated by commas.
    /// MCP does not answer on them.
    #[env("BOOKMARKS_TRUSTED_HOSTS", default = "")]
    pub trusted_hosts: String,

    /// Hostnames the MCP endpoint answers to besides localhost, separated by commas.
    #[env("BOOKMARKS_MCP_ALLOWED_HOSTS", default = "")]
    pub mcp_allowed_hosts: String,
}

impl Bookmarks {
    /// Whether the MCP endpoint answers a request made to `host`.
    pub fn allows_mcp_host(&self, host: &str) -> bool {
        let plain = |host: &str| host.trim().trim_matches(['[', ']']).to_lowercase();
        let host = plain(host);

        ["localhost", "127.0.0.1", "::1"].contains(&host.as_str())
            || self.mcp_hosts().any(|allowed| plain(&allowed) == host)
    }

    /// The extra hosts of `BOOKMARKS_MCP_ALLOWED_HOSTS`, as written.
    pub fn mcp_hosts(&self) -> impl Iterator<Item = String> {
        hosts(&self.mcp_allowed_hosts)
    }

    /// The extra hosts of `BOOKMARKS_TRUSTED_HOSTS`, as written.
    pub fn extra_hosts(&self) -> impl Iterator<Item = String> {
        hosts(&self.trusted_hosts)
    }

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

fn hosts(list: &str) -> impl Iterator<Item = String> {
    list.split(',')
        .map(|host| host.trim().to_lowercase())
        .filter(|host| !host.is_empty())
}
