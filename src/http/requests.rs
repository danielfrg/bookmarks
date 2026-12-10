use laravel::validation::{Sometimes, invalid};

use crate::actions::bookmarks::Changes;
use crate::models::Tag;

#[laravel::input]
#[validate(anyone)]
pub struct NewBookmark {
    #[validate(required, max_length(2048), url)]
    url: String,
    title: Sometimes<Option<String>>,
    description: Sometimes<Option<String>>,
    notes: Sometimes<Option<String>>,
    tags: Sometimes<Option<Vec<String>>>,
    unread: Sometimes<Option<bool>>,
}

impl NewBookmark {
    pub fn into_parts(self) -> (String, Changes) {
        let changes = Changes {
            title: text(self.title),
            description: text(self.description),
            notes: text(self.notes),
            tags: sent(self.tags),
            unread: sent(self.unread),
        };

        (self.url, changes)
    }
}

#[laravel::input]
#[validate(anyone)]
pub struct EditBookmark {
    #[validate(max_length(2048), url)]
    url: Sometimes<Option<String>>,
    title: Sometimes<Option<String>>,
    description: Sometimes<Option<String>>,
    notes: Sometimes<Option<String>>,
    tags: Sometimes<Option<Vec<String>>>,
    unread: Sometimes<Option<bool>>,
}

impl EditBookmark {
    pub fn into_parts(self) -> (Option<String>, Changes) {
        let changes = Changes {
            title: text(self.title),
            description: text(self.description),
            notes: text(self.notes),
            tags: sent(self.tags),
            unread: sent(self.unread),
        };

        (sent(self.url), changes)
    }
}

#[laravel::input]
#[validate(anyone)]
pub struct RenameTag {
    #[validate(required)]
    name: String,
}

#[laravel::input]
#[validate(anyone)]
pub struct NewToken {
    #[validate(required, max_length(100))]
    pub name: String,
}

impl RenameTag {
    /// The submitted name, normalized, or a validation error when it isn't exactly one tag name.
    pub fn single_name(&self) -> laravel::Result<String> {
        let mut names = Tag::normalize_names([&self.name]);
        if names.len() != 1 {
            invalid!(name => "The name field must be a single tag name.");
        }

        Ok(names.remove(0))
    }
}

// A text field sent empty arrives as null, and means "clear it"...
fn text(field: Sometimes<Option<String>>) -> Option<String> {
    match field {
        Sometimes::Present(value) => Some(value.unwrap_or_default()),
        Sometimes::Missing => None,
    }
}

fn sent<T>(field: Sometimes<Option<T>>) -> Option<T> {
    match field {
        Sometimes::Present(value) => value,
        Sometimes::Missing => None,
    }
}
