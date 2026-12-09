use laravel::model::{BelongsToMany, Faker, IntoCreate, create, factory, model};

use crate::models::Bookmark;

#[model]
pub struct Tag {
    pub id: i64,
    pub name: String,

    #[belongs_to_many]
    pub bookmarks: BelongsToMany<Bookmark>,
}

#[factory(Tag)]
pub struct TagFactory;

impl TagFactory {
    fn definition(fake: &mut Faker) -> impl IntoCreate<Tag> {
        create!(Tag {
            name: fake.unique().word(),
        })
    }
}
