//! Temporary: copies the data of the app this one replaces. Delete it, and the `rusqlite`
//! dependency, once the production database has been imported.

use laravel::console::{Console, command};
use laravel::db::{self, Json};
use laravel::time::Timestamp;
use rusqlite::{Connection, OpenFlags, Row};

use crate::actions::settings;
use crate::models::{Bookmark, Tag};
use crate::services::search;

/// Import the bookmarks, tags, archives, reader texts, saved searches, settings and API tokens
/// of a database of the old Go app. The database being imported into must be empty.
///
/// Ids are kept, so the archive files of the old data directory work as they are: point
/// BOOKMARKS_DATA_DIR at it, or copy its archives, favicons and previews folders.
#[command("import:legacy")]
pub async fn import_legacy(
    /// The old app's database file (bookmarks.db). It is only read.
    path: String,
    console: &mut Console,
) -> laravel::Result<()> {
    if Bookmark::query().exists().await? || Tag::query().exists().await? {
        console.error("This database already has bookmarks. Import into an empty one (migrate:fresh).");

        return Err(laravel::Error::msg("the database is not empty"));
    }

    let legacy = read(&path).map_err(|error| laravel::Error::msg(format!("could not read {path}: {error}")))?;
    console.info(format!(
        "Read {} bookmarks, {} tags, {} archives, {} reader texts, {} saved searches and {} API tokens.",
        legacy.bookmarks.len(),
        legacy.tags.len(),
        legacy.archives.len(),
        legacy.reader_texts.len(),
        legacy.saved_searches.len(),
        legacy.tokens.len(),
    ));

    db::transaction(async |_| write(&legacy).await).await?;
    settings::update(legacy.settings).await?;
    search::rebuild().await?;

    console.success("Imported. Background jobs of the old app were not carried over.");

    Ok(())
}

#[derive(Default)]
struct Legacy {
    bookmarks: Vec<LegacyBookmark>,
    tags: Vec<(i64, String)>,
    links: Vec<(i64, i64)>,
    archives: Vec<LegacyArchive>,
    reader_texts: Vec<LegacyReaderText>,
    saved_searches: Vec<LegacySavedSearch>,
    tokens: Vec<LegacyToken>,
    settings: settings::Changes,
}

struct LegacyBookmark {
    id: i64,
    url: String,
    url_normalized: String,
    title: String,
    description: String,
    notes: String,
    unread: bool,
    favicon_file: Option<String>,
    preview_file: Option<String>,
    web_archive_url: Option<String>,
    created_at: Timestamp,
    updated_at: Timestamp,
}

struct LegacyArchive {
    id: i64,
    bookmark_id: i64,
    source: String,
    content_type: String,
    file_name: String,
    display_name: String,
    file_size: i64,
    created_at: Timestamp,
}

struct LegacyReaderText {
    bookmark_id: i64,
    archive_id: Option<i64>,
    status: String,
    title: String,
    markdown: String,
    error: String,
    word_count: i64,
    extracted_at: Timestamp,
}

struct LegacySavedSearch {
    id: i64,
    name: String,
    search: String,
    any_tags: Json<Vec<String>>,
    all_tags: Json<Vec<String>>,
    excluded_tags: Json<Vec<String>>,
    filter_unread: String,
    sort_order: i64,
    created_at: Timestamp,
    updated_at: Timestamp,
}

struct LegacyToken {
    id: i64,
    name: String,
    token_hash: String,
    prefix: String,
    created_at: Timestamp,
    last_used_at: Option<Timestamp>,
}

fn read(path: &str) -> rusqlite::Result<Legacy> {
    let old = Connection::open_with_flags(path, OpenFlags::SQLITE_OPEN_READ_ONLY)?;

    let mut legacy = Legacy {
        bookmarks: rows(
            &old,
            "SELECT id, url, url_normalized, title, description, notes, unread, favicon_file, preview_file,
                web_archive_url, date_added, date_modified FROM bookmarks ORDER BY id",
            |row| {
                Ok(LegacyBookmark {
                    id: row.get(0)?,
                    url: row.get(1)?,
                    url_normalized: row.get(2)?,
                    title: row.get(3)?,
                    description: row.get(4)?,
                    notes: row.get(5)?,
                    unread: row.get(6)?,
                    favicon_file: not_empty(row.get(7)?),
                    preview_file: not_empty(row.get(8)?),
                    web_archive_url: not_empty(row.get(9)?),
                    created_at: time(row, 10)?,
                    updated_at: time(row, 11)?,
                })
            },
        )?,
        tags: rows(&old, "SELECT id, name FROM tags ORDER BY id", |row| {
            Ok((row.get(0)?, row.get(1)?))
        })?,
        links: rows(&old, "SELECT bookmark_id, tag_id FROM bookmark_tags", |row| {
            Ok((row.get(0)?, row.get(1)?))
        })?,
        archives: rows(
            &old,
            "SELECT id, bookmark_id, source, content_type, file_name, display_name, file_size, created_at
             FROM archives ORDER BY id",
            |row| {
                Ok(LegacyArchive {
                    id: row.get(0)?,
                    bookmark_id: row.get(1)?,
                    source: row.get(2)?,
                    content_type: row.get(3)?,
                    file_name: row.get(4)?,
                    display_name: row.get(5)?,
                    file_size: row.get(6)?,
                    created_at: time(row, 7)?,
                })
            },
        )?,
        reader_texts: rows(
            &old,
            "SELECT bookmark_id, archive_id, status, title, markdown, error, word_count, extracted_at
             FROM reader_texts ORDER BY bookmark_id",
            |row| {
                Ok(LegacyReaderText {
                    bookmark_id: row.get(0)?,
                    archive_id: row.get(1)?,
                    status: row.get(2)?,
                    title: row.get(3)?,
                    markdown: row.get(4)?,
                    error: row.get(5)?,
                    word_count: row.get(6)?,
                    extracted_at: time(row, 7)?,
                })
            },
        )?,
        saved_searches: rows(
            &old,
            "SELECT id, name, query, any_tags, all_tags, excluded_tags, filter_unread, sort_order,
                date_created, date_modified FROM saved_searches ORDER BY id",
            |row| {
                Ok(LegacySavedSearch {
                    id: row.get(0)?,
                    name: row.get(1)?,
                    search: row.get(2)?,
                    any_tags: tag_list(row.get(3)?),
                    all_tags: tag_list(row.get(4)?),
                    excluded_tags: tag_list(row.get(5)?),
                    filter_unread: row.get(6)?,
                    sort_order: row.get(7)?,
                    created_at: time(row, 8)?,
                    updated_at: time(row, 9)?,
                })
            },
        )?,
        tokens: rows(
            &old,
            "SELECT id, name, token_hash, prefix, created_at, last_used_at FROM api_tokens ORDER BY id",
            |row| {
                Ok(LegacyToken {
                    id: row.get(0)?,
                    name: row.get(1)?,
                    token_hash: row.get(2)?,
                    prefix: row.get(3)?,
                    created_at: time(row, 4)?,
                    last_used_at: optional_time(row, 5)?,
                })
            },
        )?,
        settings: settings::Changes::default(),
    };

    // One row per setting, each value in JSON...
    for (key, value) in rows(&old, "SELECT key, value FROM settings", |row| {
        Ok((row.get::<_, String>(0)?, row.get::<_, String>(1)?))
    })? {
        let Ok(value) = serde_json::from_str::<serde_json::Value>(&value) else {
            continue;
        };
        let settings = &mut legacy.settings;
        match key.as_str() {
            "default_unread" => settings.default_unread = value.as_bool(),
            "favicons_enabled" => settings.favicons_enabled = value.as_bool(),
            "previews_enabled" => settings.previews_enabled = value.as_bool(),
            "wayback_enabled" => settings.wayback_enabled = value.as_bool(),
            "auto_tag_rules" => settings.auto_tag_rules = value.as_str().map(str::to_owned),
            "ui" => settings.items_per_page = value["items_per_page"].as_i64().map(|items| items.clamp(10, 100)),
            _ => {}
        }
    }

    Ok(legacy)
}

async fn write(legacy: &Legacy) -> laravel::Result<()> {
    for bookmark in &legacy.bookmarks {
        db::query!(
            "INSERT INTO bookmarks (id, url, url_normalized, title, description, notes, unread, favicon_file,
                preview_file, web_archive_url, reader_status, created_at, updated_at)
             VALUES ({bookmark.id}, {bookmark.url}, {bookmark.url_normalized}, {bookmark.title},
                {bookmark.description}, {bookmark.notes}, {bookmark.unread}, {bookmark.favicon_file},
                {bookmark.preview_file}, {bookmark.web_archive_url}, 'none', {bookmark.created_at},
                {bookmark.updated_at})"
        )
        .insert()
        .await?;
    }
    for (id, name) in &legacy.tags {
        db::query!("INSERT INTO tags (id, name) VALUES ({id}, {name})")
            .insert()
            .await?;
    }
    for (bookmark_id, tag_id) in &legacy.links {
        db::query!("INSERT INTO bookmark_tag (bookmark_id, tag_id) VALUES ({bookmark_id}, {tag_id})")
            .insert()
            .await?;
    }
    for archive in &legacy.archives {
        db::query!(
            "INSERT INTO archives (id, bookmark_id, source, content_type, file_name, display_name, file_size,
                created_at)
             VALUES ({archive.id}, {archive.bookmark_id}, {archive.source}, {archive.content_type},
                {archive.file_name}, {archive.display_name}, {archive.file_size}, {archive.created_at})"
        )
        .insert()
        .await?;
    }
    for text in &legacy.reader_texts {
        db::query!(
            "INSERT INTO reader_texts (bookmark_id, archive_id, status, title, markdown, error, word_count,
                extracted_at)
             VALUES ({text.bookmark_id}, {text.archive_id}, {text.status}, {text.title}, {text.markdown},
                {text.error}, {text.word_count}, {text.extracted_at})"
        )
        .insert()
        .await?;
        db::query!("UPDATE bookmarks SET reader_status = {text.status} WHERE id = {text.bookmark_id}")
            .update()
            .await?;
    }
    for saved in &legacy.saved_searches {
        db::query!(
            "INSERT INTO saved_searches (id, name, search, any_tags, all_tags, excluded_tags, filter_unread,
                sort_order, created_at, updated_at)
             VALUES ({saved.id}, {saved.name}, {saved.search}, {saved.any_tags}, {saved.all_tags},
                {saved.excluded_tags}, {saved.filter_unread}, {saved.sort_order}, {saved.created_at},
                {saved.updated_at})"
        )
        .insert()
        .await?;
    }
    // Only hashes are stored, and both apps hash a token the same way: the old tokens keep working.
    for token in &legacy.tokens {
        db::query!(
            "INSERT INTO api_tokens (id, name, token_hash, prefix, created_at, last_used_at)
             VALUES ({token.id}, {token.name}, {token.token_hash}, {token.prefix}, {token.created_at},
                {token.last_used_at})"
        )
        .insert()
        .await?;
    }

    Ok(())
}

fn rows<T>(old: &Connection, sql: &str, read: impl FnMut(&Row<'_>) -> rusqlite::Result<T>) -> rusqlite::Result<Vec<T>> {
    old.prepare(sql)?.query_map([], read)?.collect()
}

fn time(row: &Row<'_>, index: usize) -> rusqlite::Result<Timestamp> {
    let text: String = row.get(index)?;

    text.parse()
        .map_err(|error| rusqlite::Error::FromSqlConversionFailure(index, rusqlite::types::Type::Text, Box::new(error)))
}

fn optional_time(row: &Row<'_>, index: usize) -> rusqlite::Result<Option<Timestamp>> {
    match row.get::<_, Option<String>>(index)? {
        Some(text) if !text.is_empty() => time(row, index).map(Some),
        _ => Ok(None),
    }
}

fn not_empty(text: String) -> Option<String> {
    Some(text).filter(|text| !text.is_empty())
}

fn tag_list(text: String) -> Json<Vec<String>> {
    Json(Tag::normalize_names([text]))
}
