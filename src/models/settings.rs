use laravel::model::{create, model};
use laravel::time::Timestamp;

pub const DEFAULT_ITEMS_PER_PAGE: i64 = 30;

/// The app's settings: a single row, created with the defaults the first time it is read.
#[model(table = "settings")]
pub struct Settings {
    pub id: i64,
    /// A new bookmark is unread unless the save says otherwise.
    pub default_unread: bool,
    pub items_per_page: i64,
    pub favicons_enabled: bool,
    pub previews_enabled: bool,
    /// Ask the Wayback Machine to save the page of each new bookmark.
    pub wayback_enabled: bool,
    /// One rule per line, read by `support::auto_tags`.
    pub auto_tag_rules: String,
    pub created_at: Timestamp,
    pub updated_at: Timestamp,
}

impl Settings {
    const ID: i64 = 1;

    pub async fn current() -> laravel::Result<Self> {
        Self::first_or_create(
            Self::id.eq(Self::ID),
            create!(Settings {
                id: Self::ID,
                default_unread: false,
                items_per_page: DEFAULT_ITEMS_PER_PAGE,
                favicons_enabled: true,
                previews_enabled: true,
                wayback_enabled: false,
                auto_tag_rules: String::new(),
            }),
        )
        .await
    }
}
