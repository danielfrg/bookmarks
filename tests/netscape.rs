use app::services::netscape::{self, Entry};
use laravel::time::Timestamp;

const FILE: &str = r#"<!DOCTYPE NETSCAPE-Bookmark-file-1>
<META HTTP-EQUIV="Content-Type" CONTENT="text/html; charset=UTF-8">
<TITLE>Bookmarks</TITLE>
<H1>Bookmarks</H1>
<DL><p>
<DT><H3>Folder</H3>
<DL><p>
<DT><A HREF="https://example.com/a" ADD_DATE="1700000000" LAST_MODIFIED="1700000500" TOREAD="1" TAGS="rust, web ,">First &amp; best</A>
<DD>A description[bookmarks-notes]Some **notes**[/bookmarks-notes]
<DT><A HREF="https://example.com/b" ADD_DATE="1700000000000">Second</A>
</DL><p>
<DT><A HREF=" https://example.com/c ">Third</A>
<DD>Only a description
</DL><p>
"#;

fn at(seconds: i64) -> Option<Timestamp> {
    Some(Timestamp::from_second(seconds).unwrap())
}

#[test]
fn every_link_is_read_in_order() {
    let entries = netscape::parse(FILE);

    assert_eq!(
        entries,
        [
            Entry {
                url: "https://example.com/a".into(),
                title: "First & best".into(),
                description: "A description".into(),
                notes: "Some **notes**".into(),
                tags: vec!["rust".into(), "web".into()],
                unread: true,
                added: at(1_700_000_000),
                modified: at(1_700_000_500),
            },
            Entry {
                url: "https://example.com/b".into(),
                title: "Second".into(),
                // Written in milliseconds by some exporters...
                added: at(1_700_000_000),
                ..Default::default()
            },
            Entry {
                url: "https://example.com/c".into(),
                title: "Third".into(),
                description: "Only a description".into(),
                ..Default::default()
            },
        ]
    );
}

#[test]
fn a_file_without_links_has_no_entries() {
    assert!(netscape::parse("").is_empty());
    assert!(netscape::parse("<html><body><p>Not bookmarks</p></body></html>").is_empty());
}

#[test]
fn bad_dates_are_ignored() {
    let entries =
        netscape::parse(r#"<DL><DT><A HREF="https://example.com/" ADD_DATE="soon" LAST_MODIFIED="0">x</A></DL>"#);

    assert_eq!(entries[0].added, None);
    assert_eq!(entries[0].modified, None);
}
