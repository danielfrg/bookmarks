use crate::models::Settings;

/// The settings a caller may change; `None` leaves one as it is.
#[derive(Default)]
pub struct Changes {
    pub default_unread: Option<bool>,
    pub items_per_page: Option<i64>,
    pub favicons_enabled: Option<bool>,
    pub previews_enabled: Option<bool>,
    pub wayback_enabled: Option<bool>,
    pub auto_tag_rules: Option<String>,
}

pub async fn update(changes: Changes) -> laravel::Result<Settings> {
    let mut settings = Settings::current().await?;
    let mut update = settings.update();

    if let Some(default_unread) = changes.default_unread {
        update = update.default_unread(default_unread);
    }
    if let Some(items_per_page) = changes.items_per_page {
        update = update.items_per_page(items_per_page);
    }
    if let Some(favicons_enabled) = changes.favicons_enabled {
        update = update.favicons_enabled(favicons_enabled);
    }
    if let Some(previews_enabled) = changes.previews_enabled {
        update = update.previews_enabled(previews_enabled);
    }
    if let Some(wayback_enabled) = changes.wayback_enabled {
        update = update.wayback_enabled(wayback_enabled);
    }
    if let Some(auto_tag_rules) = changes.auto_tag_rules {
        update = update.auto_tag_rules(auto_tag_rules);
    }

    update.await?;

    Ok(settings)
}
