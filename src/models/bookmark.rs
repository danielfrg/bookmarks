use laravel::model::{BelongsToMany, Faker, IntoCreate, create, factory, model};
use laravel::time::Timestamp;

use crate::models::Tag;

#[model]
pub struct Bookmark {
    pub id: i64,
    pub url: String,
    pub url_normalized: String,
    #[default]
    pub title: String,
    #[default]
    pub description: String,
    #[default]
    pub notes: String,
    #[default]
    pub unread: bool,
    pub favicon_file: Option<String>,
    pub preview_file: Option<String>,
    pub web_archive_url: Option<String>,
    pub created_at: Timestamp,
    pub updated_at: Timestamp,

    #[belongs_to_many]
    pub tags: BelongsToMany<Tag>,
}

#[factory(Bookmark)]
pub struct BookmarkFactory;

impl BookmarkFactory {
    fn definition(fake: &mut Faker) -> impl IntoCreate<Bookmark> {
        let url = format!("https://example.com/{}", fake.unique().slug());

        create!(Bookmark {
            url: &url,
            url_normalized: &url,
            title: fake.sentence(),
        })
    }

    pub fn unread(self) -> Self {
        self.state(|bookmark, _| bookmark.unread(true))
    }
}
