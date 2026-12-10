use app::actions::bookmarks::{self, Changes, Saved};
use app::actions::tags;
use app::models::{Bookmark, Sort, Tag};
use app::services::search::{self, Hit, Search};
use app::support::query::parse;
use laravel::db;
use laravel::model::update;
use laravel::testing::prelude::*;

async fn add(app: &Application, url: &str, title: &str, tag_names: &[&str]) -> laravel::Result<i64> {
    // A minute apart, so "newest first" is the reverse of creation order...
    app.travel(1.minute());

    let changes = Changes {
        title: Some(title.to_owned()),
        tags: Some(tag_names.iter().map(|name| (*name).to_owned()).collect()),
        ..Default::default()
    };
    let (Saved::Created(bookmark) | Saved::Merged(bookmark)) = bookmarks::save(url, changes).await?;

    Ok(bookmark.id)
}

fn searching(query: &str) -> Search {
    Search {
        expr: parse(query).unwrap_or_else(|error| panic!("parse({query:?}): {error}")),
        unread: None,
        sort: Sort::AddedDesc,
        snippets: false,
    }
}

async fn hits(search: &Search) -> laravel::Result<Vec<Hit>> {
    search.hits(50, 0).await
}

async fn ids(search: &Search) -> laravel::Result<Vec<i64>> {
    Ok(hits(search).await?.iter().map(|hit| hit.bookmark.id).collect())
}

async fn found(query: &str) -> laravel::Result<Vec<i64>> {
    let mut ids = ids(&searching(query)).await?;
    ids.sort_unstable();

    Ok(ids)
}

#[laravel::test]
async fn words_match_as_prefixes_and_phrases_match_whole(app: Application) -> laravel::Result<()> {
    let a = add(&app, "https://a.test", "SQLite FTS5", &[]).await?;
    add(&app, "https://b.test", "Other", &[]).await?;

    assert_eq!(found("sql").await?, [a]);
    assert_eq!(found("SQLITE").await?, [a]);
    assert_eq!(found(r#""sqlite fts5""#).await?, [a]);
    assert_eq!(found(r#""fts5 sqlite""#).await?, [] as [i64; 0]);
    assert_eq!(found("lite").await?, [] as [i64; 0]);

    Ok(())
}

#[laravel::test]
async fn every_indexed_field_is_searched(app: Application) -> laravel::Result<()> {
    let id = add(&app, "https://findme.test/path", "Title", &["tagged"]).await?;
    let mut bookmark = Bookmark::find_or_fail(id).await?;
    update!(bookmark {
        description: "describing",
        notes: "noted"
    })
    .await?;
    search::index(id).await?;
    add(&app, "https://b.test", "Other", &[]).await?;

    for query in ["title", "describing", "noted", "findme", "tagged"] {
        assert_eq!(found(query).await?, [id], "{query}");
    }

    Ok(())
}

#[laravel::test]
async fn tags_keywords_and_booleans(app: Application) -> laravel::Result<()> {
    let b1 = add(&app, "https://1.test", "one", &["speaking"]).await?;
    let b2 = add(&app, "https://2.test", "two", &["speaking"]).await?;
    let b3 = add(&app, "https://3.test", "three", &["a"]).await?;
    let b4 = add(&app, "https://4.test", "four", &["b"]).await?;
    let b5 = add(&app, "https://5.test", "five", &[]).await?;
    let mut unread = Bookmark::find_or_fail(b1).await?;
    update!(unread { unread: true }).await?;
    let all = vec![b1, b2, b3, b4, b5];

    let cases: [(&str, Vec<i64>); 12] = [
        ("#speaking !unread", vec![b1]),
        ("#speaking not !unread", vec![b2]),
        ("#a or #b", vec![b3, b4]),
        ("not #a", vec![b1, b2, b4, b5]),
        ("!untagged", vec![b5]),
        ("!basic", vec![]),
        ("!noarchive", all.clone()),
        ("!noarchive or !basic", all.clone()),
        ("!bogus", all.clone()),
        (r#""""#, all.clone()),
        ("(#a or #b) four", vec![b4]),
        ("#SPEAKING", vec![b1, b2]),
    ];
    for (query, expected) in cases {
        assert_eq!(found(query).await?, expected, "{query}");
        assert_eq!(searching(query).count().await?, expected.len() as u64, "{query} count");
    }

    Ok(())
}

#[laravel::test]
async fn unread_sorting_and_paging(app: Application) -> laravel::Result<()> {
    let a = add(&app, "https://a.test", "Charlie", &[]).await?;
    let b = add(&app, "https://b.test", "alpha", &[]).await?;
    let c = add(&app, "https://c.test", "Bravo", &[]).await?;
    let d = add(&app, "https://d.test", "delta", &[]).await?;
    let mut unread = Bookmark::find_or_fail(d).await?;
    update!(unread { unread: true }).await?;

    let with = |unread: Option<bool>, sort: Sort| Search {
        unread,
        sort,
        ..searching("")
    };

    assert_eq!(ids(&with(None, Sort::AddedDesc)).await?, [d, c, b, a]);
    assert_eq!(ids(&with(Some(false), Sort::AddedDesc)).await?, [c, b, a]);
    assert_eq!(ids(&with(Some(true), Sort::AddedDesc)).await?, [d]);
    assert_eq!(with(Some(false), Sort::AddedDesc).count().await?, 3);

    assert_eq!(ids(&with(None, Sort::AddedAsc)).await?, [a, b, c, d]);
    assert_eq!(ids(&with(None, Sort::ModifiedDesc)).await?, [d, c, b, a]);
    assert_eq!(ids(&with(None, Sort::ModifiedAsc)).await?, [a, b, c, d]);
    assert_eq!(ids(&with(None, Sort::TitleAsc)).await?, [b, c, a, d]);
    assert_eq!(ids(&with(None, Sort::TitleDesc)).await?, [d, a, c, b]);
    assert_eq!(ids(&with(None, Sort::Relevance)).await?, [d, c, b, a]);

    let page: Vec<i64> = with(None, Sort::AddedAsc)
        .hits(2, 1)
        .await?
        .iter()
        .map(|hit| hit.bookmark.id)
        .collect();
    assert_eq!(page, [b, c]);
    assert_eq!(with(None, Sort::AddedAsc).count().await?, 4);

    Ok(())
}

#[laravel::test]
async fn relevance_ranks_title_hits_over_notes_hits(app: Application) -> laravel::Result<()> {
    let title = add(&app, "https://a.test", "Kubernetes guide", &[]).await?;
    // The notes-only match is newer, so "newest first" would put it first.
    let notes = add(&app, "https://b.test", "Misc", &[]).await?;
    let mut bookmark = Bookmark::find_or_fail(notes).await?;
    update!(bookmark {
        notes: "all about kubernetes here"
    })
    .await?;
    search::index(notes).await?;

    let by_relevance = |query: &str| Search {
        sort: Sort::Relevance,
        snippets: true,
        ..searching(query)
    };

    assert_eq!(ids(&by_relevance("kubernetes")).await?, [title, notes]);
    assert_eq!(ids(&searching("kubernetes")).await?, [notes, title]);

    // No positive text term to rank by: newest first, and no error.
    assert_eq!(ids(&by_relevance("not kubernetes")).await?, [] as [i64; 0]);
    assert_eq!(by_relevance("#x or kubernetes").count().await?, 2);
    assert_eq!(ids(&by_relevance("#x or kubernetes")).await?, [notes, title]);

    Ok(())
}

#[laravel::test]
async fn snippets_highlight_the_match_when_asked_for(app: Application) -> laravel::Result<()> {
    let id = add(&app, "https://a.test", "Plain", &[]).await?;
    let mut bookmark = Bookmark::find_or_fail(id).await?;
    update!(bookmark {
        notes: "The body talks about adrenaline rushes at length."
    })
    .await?;
    search::index(id).await?;
    add(&app, "https://b.test", "Other", &[]).await?;

    let with_snippets = Search {
        snippets: true,
        ..searching("adrenaline")
    };
    let found = hits(&with_snippets).await?;
    assert_eq!(found.len(), 1);
    assert!(found[0].snippet.contains("**adrenaline**"), "{}", found[0].snippet);

    let without = hits(&searching("adrenaline")).await?;
    assert_eq!(without[0].snippet, "");

    let no_text = Search {
        snippets: true,
        ..searching("!noarchive")
    };
    assert!(hits(&no_text).await?.iter().all(|hit| hit.snippet.is_empty()));

    Ok(())
}

#[laravel::test]
async fn hostile_input_is_never_read_as_fts_syntax(app: Application) -> laravel::Result<()> {
    add(&app, "https://a.test", "c++ a:b NEAR title:foo it's", &[]).await?;

    let inputs = [
        "c++",
        r#""unclosed"#,
        "a:b",
        "NEAR",
        "*",
        "-x",
        "title:foo",
        "'",
        "AND OR",
        r#""a" NEAR/2 b"#,
        "foo*",
        "^x",
        "a OR",
        "(",
        r"\",
        r#"say "hi" \" there"#,
    ];
    for input in inputs {
        let Ok(expr) = parse(input) else {
            continue;
        };
        let search = Search {
            expr,
            unread: None,
            sort: Sort::Relevance,
            snippets: true,
        };

        search
            .count()
            .await
            .unwrap_or_else(|error| panic!("count {input:?}: {error}"));
        search
            .hits(50, 0)
            .await
            .unwrap_or_else(|error| panic!("hits {input:?}: {error}"));
    }

    Ok(())
}

#[laravel::test]
async fn hits_carry_their_tags(app: Application) -> laravel::Result<()> {
    add(&app, "https://a.test", "Hello", &["x", "y"]).await?;

    let found = hits(&searching("hello")).await?;
    let mut names: Vec<&str> = found[0].bookmark.tags.iter().map(|tag| tag.name.as_str()).collect();
    names.sort_unstable();

    assert_eq!(names, ["x", "y"]);

    Ok(())
}

#[laravel::test]
async fn the_index_follows_every_write(app: Application) -> laravel::Result<()> {
    let a = add(&app, "https://a.test", "One", &["oldname"]).await?;
    let b = add(&app, "https://b.test", "Two", &["other"]).await?;
    assert_eq!(found("oldname").await?, [a]);

    let old = Tag::first_where(Tag::name.eq("oldname")).await?.unwrap();
    tags::rename(old, "newname").await?;
    assert_eq!(found("newname").await?, [a]);
    assert_eq!(found("oldname").await?, [] as [i64; 0]);

    let other = Tag::first_where(Tag::name.eq("other")).await?.unwrap();
    tags::rename(other, "newname").await?;
    assert_eq!(found("newname").await?, [a, b]);
    assert_eq!(found("other").await?, [] as [i64; 0]);

    let bookmark = Bookmark::find_or_fail(a).await?;
    bookmarks::update(
        bookmark,
        None,
        Changes {
            title: Some("Zebra".into()),
            ..Default::default()
        },
    )
    .await?;
    assert_eq!(found("zebra").await?, [a]);
    assert_eq!(found("one").await?, [] as [i64; 0]);

    let bookmark = Bookmark::find_or_fail(a).await?;
    bookmarks::update(
        bookmark,
        None,
        Changes {
            tags: Some(vec!["fresh".into()]),
            ..Default::default()
        },
    )
    .await?;
    assert_eq!(found("fresh").await?, [a]);
    assert_eq!(found("newname").await?, [b]);

    let newname = Tag::first_where(Tag::name.eq("newname")).await?.unwrap();
    tags::delete(newname).await?;
    assert_eq!(found("newname").await?, [] as [i64; 0]);
    assert_eq!(found("two").await?, [b]);

    bookmarks::delete(Bookmark::find_or_fail(a).await?).await?;
    assert_eq!(found("zebra").await?, [] as [i64; 0]);
    let rows = db::query!("SELECT COUNT(*) FROM bookmarks_fts").scalar::<i64>().await?;
    assert_eq!(rows, Some(1));

    Ok(())
}

#[laravel::test]
async fn rebuild_indexes_rows_written_another_way(_app: Application) -> laravel::Result<()> {
    let tag = Tag::factory().create().await?;
    let bookmark = Bookmark::factory()
        .has(Bookmark::tags, &tag)
        .state(|bookmark, _| bookmark.title("Handmade"))
        .create()
        .await?;
    assert_eq!(found("handmade").await?, [] as [i64; 0]);

    search::rebuild().await?;

    assert_eq!(found("handmade").await?, [bookmark.id]);
    assert_eq!(found(&tag.name).await?, [bookmark.id]);

    Ok(())
}

#[laravel::test]
async fn a_failed_save_leaves_no_index_row(_app: Application) -> laravel::Result<()> {
    let result: laravel::Result<()> = db::transaction(async |_| {
        bookmarks::save("https://a.test", Changes::default()).await?;

        Err(laravel::Error::msg("fail after the save"))
    })
    .await;
    assert!(result.is_err());

    let rows = db::query!("SELECT COUNT(*) FROM bookmarks_fts").scalar::<i64>().await?;
    assert_eq!(rows, Some(0));
    assert_eq!(Bookmark::query().count().await?, 0);

    Ok(())
}
