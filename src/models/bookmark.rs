use laravel::db::{self, Builder};
use laravel::model::{BelongsToMany, Faker, HasMany, IntoCreate, create, factory, model};
use laravel::prelude::*;
use laravel::time::Timestamp;
use serde::{Deserialize, Serialize};

use crate::models::{Archive, ReaderStatus, Source, Tag};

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
    #[default]
    pub reader_status: ReaderStatus,
    pub created_at: Timestamp,
    pub updated_at: Timestamp,

    #[belongs_to_many]
    pub tags: BelongsToMany<Tag>,

    #[has_many]
    pub archives: HasMany<Archive>,
}

#[derive(Clone, Copy, Debug, PartialEq, Eq, Serialize, Deserialize, Enum)]
#[serde(rename_all = "snake_case")]
pub enum Sort {
    AddedDesc,
    AddedAsc,
    ModifiedDesc,
    ModifiedAsc,
    TitleAsc,
    TitleDesc,
    /// Best match first; the search service orders by rank, and the rest falls back to newest first.
    Relevance,
}

impl Sort {
    pub const fn as_str(self) -> &'static str {
        match self {
            Self::AddedDesc => "added_desc",
            Self::AddedAsc => "added_asc",
            Self::ModifiedDesc => "modified_desc",
            Self::ModifiedAsc => "modified_asc",
            Self::TitleAsc => "title_asc",
            Self::TitleDesc => "title_desc",
            Self::Relevance => "relevance",
        }
    }
}

impl Bookmark {
    /// Loads what a bookmark is shown with: its tags and its archives.
    pub fn detailed(query: Builder<Bookmark>) -> Builder<Bookmark> {
        query.with((Bookmark::tags, Bookmark::archives))
    }

    /// Loads the same on a bookmark already in hand.
    pub async fn load_details(&mut self) -> laravel::Result<()> {
        self.load((Bookmark::tags, Bookmark::archives)).await
    }

    /// The newest archive, as the details list them. Needs `archives` loaded.
    pub fn latest_archive(&self) -> Option<&Archive> {
        self.archives
            .iter()
            .max_by_key(|archive| (archive.created_at, archive.id))
    }

    /// At least one archive, and every one a basic server capture. Needs `archives` loaded.
    pub fn has_only_basic_captures(&self) -> bool {
        !self.archives.is_empty() && self.archives.iter().all(|archive| archive.source == Source::Server)
    }

    /// The newest archive reader text can be extracted from. Needs `archives` loaded.
    pub fn latest_readable_archive(&self) -> Option<&Archive> {
        self.archives
            .iter()
            .filter(|archive| archive.is_readable())
            .max_by_key(|archive| (archive.created_at, archive.id))
    }

    /// Orders a list of bookmarks, with the id as a tie-breaker so pages are stable.
    pub fn sorted(query: Builder<Bookmark>, sort: Sort) -> Builder<Bookmark> {
        match sort {
            Sort::AddedDesc | Sort::Relevance => query
                .order_by(Bookmark::created_at.desc())
                .order_by(Bookmark::id.desc()),
            Sort::AddedAsc => query.order_by(Bookmark::created_at).order_by(Bookmark::id),
            Sort::ModifiedDesc => query
                .order_by(Bookmark::updated_at.desc())
                .order_by(Bookmark::id.desc()),
            Sort::ModifiedAsc => query.order_by(Bookmark::updated_at).order_by(Bookmark::id),
            Sort::TitleAsc => query.order_by(db::raw!("lower(title)")).order_by(Bookmark::id),
            Sort::TitleDesc => query
                .order_by(db::raw!("lower(title)").desc())
                .order_by(Bookmark::id.desc()),
        }
    }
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
