use std::collections::BTreeSet;

use laravel::model::{BelongsToMany, Faker, IntoCreate, create, factory, model};

use crate::models::Bookmark;

#[model]
pub struct Tag {
    pub id: i64,
    pub name: String,

    #[belongs_to_many]
    pub bookmarks: BelongsToMany<Bookmark>,
}

pub const MAX_TAG_LENGTH: usize = 64;

impl Tag {
    /// Splits every entry on commas and whitespace, lower-cases, drops empty and over-long names,
    /// de-duplicates and sorts.
    pub fn normalize_names<S: AsRef<str>>(names: impl IntoIterator<Item = S>) -> Vec<String> {
        let unique: BTreeSet<String> = names
            .into_iter()
            .flat_map(|entry| {
                entry
                    .as_ref()
                    .split(|c: char| c == ',' || c.is_whitespace())
                    .map(str::to_lowercase)
                    .collect::<Vec<_>>()
            })
            .filter(|name| !name.is_empty() && name.chars().count() <= MAX_TAG_LENGTH)
            .collect();

        unique.into_iter().collect()
    }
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
