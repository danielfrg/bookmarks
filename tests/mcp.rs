use app::actions::archives::{self, NewArchive};
use app::actions::bookmarks::{self, Capture, Changes, Saved};
use app::actions::tokens;
use app::jobs::{CapturePage, ExtractReaderText, FetchMetadata};
use app::models::{Bookmark, Source};
use laravel::queue;
use laravel::testing::prelude::*;
use serde_json::Value;

fn mcp_on_another_host() -> Application {
    app::testing::configure()
        .with_env("BOOKMARKS_MCP_ALLOWED_HOSTS", "Bookmarks.Example.com, [2001:db8::1]")
        .create()
}

async fn rpc(app: &Application, method: &str, params: Value) -> Value {
    app.post("/mcp")
        .json(json!({ "jsonrpc": "2.0", "id": 7, "method": method, "params": params }))
        .await
        .assert_ok()
        .json()
}

/// Calls a tool and returns what it answered, which must not be an error.
async fn call(app: &Application, tool: &str, arguments: Value) -> Value {
    let answer = rpc(app, "tools/call", json!({ "name": tool, "arguments": arguments })).await;
    assert_eq!(answer["result"]["isError"], false, "{answer}");

    let output = answer["result"]["structuredContent"].clone();
    let text: Value = serde_json::from_str(answer["result"]["content"][0]["text"].as_str().unwrap()).unwrap();
    assert_eq!(
        text, output,
        "the text is the same output, for clients that only read text"
    );

    output
}

/// Calls a tool that must refuse, and returns its message.
async fn refusal(app: &Application, tool: &str, arguments: Value) -> String {
    let answer = rpc(app, "tools/call", json!({ "name": tool, "arguments": arguments })).await;
    assert_eq!(answer["result"]["isError"], true, "{answer}");

    answer["result"]["content"][0]["text"].as_str().unwrap().to_owned()
}

async fn bookmark(url: &str, title: &str, tags: &[&str]) -> laravel::Result<Bookmark> {
    let changes = Changes {
        title: Some(title.to_owned()),
        tags: Some(tags.iter().map(|tag| (*tag).to_owned()).collect()),
        ..Default::default()
    };
    let (Saved::Created(bookmark) | Saved::Merged(bookmark)) =
        bookmarks::save_with(url, changes, Capture::None).await?;

    Ok(bookmark)
}

async fn with_reader_text(app: &Application, bookmark: &Bookmark) -> laravel::Result<()> {
    let contents = std::fs::read(format!("{}/tests/fixtures/article.html", env!("CARGO_MANIFEST_DIR"))).unwrap();
    archives::add(
        bookmark,
        NewArchive {
            source: Source::Extension,
            content_type: "text/html".into(),
            display_name: "page.html".into(),
            contents,
        },
    )
    .await?;
    app.job(ExtractReaderText {
        bookmark_id: bookmark.id,
    })
    .await
    .assert_succeeded();

    Ok(())
}

#[laravel::test]
async fn a_client_is_told_what_the_server_is(app: Application) {
    let answer = rpc(
        &app,
        "initialize",
        json!({ "protocolVersion": "2025-03-26", "capabilities": {}, "clientInfo": { "name": "test", "version": "1" } }),
    )
    .await;

    assert_eq!(answer["jsonrpc"], "2.0");
    assert_eq!(answer["id"], 7);
    assert_eq!(answer["result"]["protocolVersion"], "2025-03-26");
    assert_eq!(answer["result"]["serverInfo"]["name"], "bookmarks");
    assert_eq!(answer["result"]["capabilities"], json!({ "tools": {} }));
    assert!(
        answer["result"]["instructions"]
            .as_str()
            .unwrap()
            .contains("search_bookmarks")
    );

    let unknown = rpc(&app, "initialize", json!({ "protocolVersion": "1999-01-01" })).await;
    assert_eq!(unknown["result"]["protocolVersion"], "2025-11-25");

    assert_eq!(rpc(&app, "ping", json!({})).await["result"], json!({}));
}

#[laravel::test]
async fn a_notification_gets_no_answer(app: Application) {
    let response = app
        .post("/mcp")
        .json(json!({ "jsonrpc": "2.0", "method": "notifications/initialized" }))
        .await;

    response.assert_accepted();
    assert_eq!(response.text(), "");
}

#[laravel::test]
async fn what_is_not_understood_is_a_json_rpc_error(app: Application) {
    assert_eq!(rpc(&app, "resources/list", json!({})).await["error"]["code"], -32601);
    assert_eq!(
        rpc(&app, "tools/call", json!({ "name": "delete_everything" })).await["error"]["code"],
        -32602
    );
    assert_eq!(rpc(&app, "tools/call", json!({})).await["error"]["code"], -32602);

    // The framework turns away a JSON body it cannot read before the endpoint sees it.
    app.post("/mcp")
        .header("content-type", "application/json")
        .body("{nope")
        .await
        .assert_status(400);
    let not_json = app
        .post("/mcp")
        .header("content-type", "text/plain")
        .body("nope")
        .await
        .json();
    assert_eq!(not_json["error"]["code"], -32700);
    assert_eq!(not_json["id"], json!(null));

    let batch = app
        .post("/mcp")
        .json(json!([{ "jsonrpc": "2.0", "id": 1, "method": "ping" }]))
        .await
        .json();
    assert_eq!(batch["error"]["code"], -32600);
}

#[laravel::test]
async fn the_four_tools_are_listed_with_their_schemas(app: Application) {
    let answer = rpc(&app, "tools/list", json!({})).await;
    let tools = answer["result"]["tools"].as_array().unwrap();

    let names: Vec<&str> = tools.iter().map(|tool| tool["name"].as_str().unwrap()).collect();
    assert_eq!(
        names,
        ["search_bookmarks", "read_bookmark", "list_tags", "add_bookmark"]
    );
    for tool in tools {
        assert!(!tool["description"].as_str().unwrap().is_empty());
        assert_eq!(tool["inputSchema"]["type"], "object");
        assert_eq!(tool["outputSchema"]["type"], "object");
        assert_eq!(tool["annotations"]["readOnlyHint"], tool["name"] != "add_bookmark");
        assert_eq!(tool["annotations"]["destructiveHint"], false);
    }
}

#[laravel::test]
async fn search_finds_bookmarks_in_pages(app: Application) -> laravel::Result<()> {
    for n in 1..=3 {
        bookmark(
            &format!("https://example.com/rust/{n}"),
            &format!("Rust notes {n}"),
            &["rust"],
        )
        .await?;
    }
    bookmark("https://example.com/go", "Go notes", &["go"]).await?;

    let first = call(&app, "search_bookmarks", json!({ "query": "rust", "limit": 2 })).await;
    assert_eq!(first["total"], 3);
    assert_eq!(first["next_offset"], 2);
    assert_eq!(first["results"].as_array().unwrap().len(), 2);
    let hit = &first["results"][0];
    assert!(hit["title"].as_str().unwrap().starts_with("Rust notes"));
    assert_eq!(hit["tags"], json!(["rust"]));
    assert_eq!(hit["reader_status"], "none");
    assert!(hit["snippet"].as_str().unwrap().to_lowercase().contains("rust"));
    assert_eq!(hit["date_added"].as_str().unwrap().len(), "2026-01-02T03:04:05Z".len());

    let second = call(
        &app,
        "search_bookmarks",
        json!({ "query": "rust", "limit": 2, "offset": 2 }),
    )
    .await;
    assert_eq!(second["results"].as_array().unwrap().len(), 1);
    assert_eq!(second["next_offset"], json!(null));

    let tagged = call(&app, "search_bookmarks", json!({ "query": "#go" })).await;
    assert_eq!(tagged["total"], 1);
    assert_eq!(tagged["results"][0]["url"], "https://example.com/go");

    let nothing = call(&app, "search_bookmarks", json!({ "query": "haskell" })).await;
    assert_eq!(nothing, json!({ "results": [], "total": 0, "next_offset": null }));

    Ok(())
}

#[laravel::test]
async fn search_refuses_what_it_cannot_do(app: Application) {
    for arguments in [
        json!({ "query": "a", "limit": 51 }),
        json!({ "query": "a", "limit": -1 }),
    ] {
        assert_eq!(
            refusal(&app, "search_bookmarks", arguments).await,
            "limit: must be between 1 and 50"
        );
    }
    assert_eq!(
        refusal(&app, "search_bookmarks", json!({ "query": "a", "offset": -1 })).await,
        "offset: must not be negative"
    );
    assert!(
        refusal(&app, "search_bookmarks", json!({ "query": "(unclosed" }))
            .await
            .starts_with("query: ")
    );
    assert!(
        refusal(&app, "search_bookmarks", json!({ "query": 5 }))
            .await
            .starts_with("Invalid arguments")
    );
}

#[laravel::test]
async fn a_bookmark_is_read_as_markdown_in_pages(app: Application) -> laravel::Result<()> {
    let saved = bookmark("https://example.com/article", "An article", &["reading"]).await?;
    with_reader_text(&app, &saved).await?;

    let whole = call(&app, "read_bookmark", json!({ "id": saved.id, "max_chars": 30000 })).await;
    assert_eq!(whole["id"], saved.id);
    assert_eq!(whole["url"], "https://example.com/article");
    assert_eq!(whole["tags"], json!(["reading"]));
    assert_eq!(whole["reader_status"], "ok");
    let text = whole["reader_text"]["markdown"].as_str().unwrap();
    assert!(
        !text.contains("<html") && !text.contains("<p>"),
        "markdown, never the archive's HTML"
    );
    assert!(whole["reader_text"]["word_count"].as_i64().unwrap() > 0);

    let mut offset = 0;
    let mut joined = String::new();
    loop {
        let page = call(
            &app,
            "read_bookmark",
            json!({ "id": saved.id, "offset": offset, "max_chars": 600 }),
        )
        .await;
        let reader = &page["reader_text"];
        assert_eq!(reader["offset"], offset);
        assert_eq!(reader["total_chars"], whole["reader_text"]["total_chars"]);
        joined.push_str(reader["markdown"].as_str().unwrap());
        match reader["next_offset"].as_u64() {
            Some(next) => offset = next,
            None => break,
        }
    }
    assert_eq!(joined, text);

    Ok(())
}

#[laravel::test]
async fn a_bookmark_without_text_is_read_without_it(app: Application) -> laravel::Result<()> {
    let saved = bookmark("https://example.com/plain", "Plain", &[]).await?;

    let read = call(&app, "read_bookmark", json!({ "id": saved.id })).await;

    assert_eq!(read["title"], "Plain");
    assert_eq!(read["reader_status"], "none");
    assert_eq!(read["reader_text"], json!(null));

    assert_eq!(
        refusal(&app, "read_bookmark", json!({ "id": 999 })).await,
        "Bookmark not found"
    );
    assert_eq!(
        refusal(&app, "read_bookmark", json!({ "id": saved.id, "max_chars": 30001 })).await,
        "max_chars: must be between 1 and 30000"
    );
    assert!(
        refusal(&app, "read_bookmark", json!({}))
            .await
            .starts_with("Invalid arguments")
    );

    Ok(())
}

#[laravel::test]
async fn reading_past_the_end_is_refused(app: Application) -> laravel::Result<()> {
    let saved = bookmark("https://example.com/article", "An article", &[]).await?;
    with_reader_text(&app, &saved).await?;

    assert_eq!(
        refusal(&app, "read_bookmark", json!({ "id": saved.id, "offset": 10_000_000 })).await,
        "offset: is past the end of the text"
    );

    Ok(())
}

#[laravel::test]
async fn tags_are_listed_with_their_counts(app: Application) -> laravel::Result<()> {
    assert_eq!(call(&app, "list_tags", json!({})).await, json!({ "tags": [] }));

    bookmark("https://example.com/a", "A", &["rust", "web"]).await?;
    bookmark("https://example.com/b", "B", &["rust"]).await?;

    assert_eq!(
        call(&app, "list_tags", json!({})).await,
        json!({ "tags": [{ "name": "rust", "count": 2 }, { "name": "web", "count": 1 }] })
    );

    Ok(())
}

#[laravel::test]
async fn adding_a_link_saves_it_like_any_other_save(app: Application) -> laravel::Result<()> {
    let queue = queue::fake();

    let added = call(
        &app,
        "add_bookmark",
        json!({ "url": "https://example.com/new", "title": "New", "tags": ["Rust"], "notes": "From an agent", "unread": true }),
    )
    .await;

    assert_eq!(added["created"], true);
    assert_eq!(added["url"], "https://example.com/new");
    let bookmark = Bookmark::query()
        .with(Bookmark::tags)
        .find_or_fail(added["id"].as_i64().unwrap())
        .await?;
    assert_eq!(bookmark.title, "New");
    assert_eq!(bookmark.notes, "From an agent");
    assert!(bookmark.unread);
    assert_eq!(bookmark.tags[0].name, "rust");
    queue.assert_pushed_times::<FetchMetadata>(1);
    queue.assert_pushed_times::<CapturePage>(1);
    assert_eq!(
        call(&app, "search_bookmarks", json!({ "query": "agent" })).await["total"],
        1
    );

    Ok(())
}

#[laravel::test]
async fn adding_a_saved_link_only_adds_tags(app: Application) -> laravel::Result<()> {
    let saved = bookmark("https://example.com/kept", "Mine", &["mine"]).await?;

    let added = call(
        &app,
        "add_bookmark",
        json!({ "url": "https://EXAMPLE.com/kept/", "title": "Theirs", "tags": ["extra"], "notes": "Theirs", "unread": true }),
    )
    .await;

    assert_eq!(
        added,
        json!({ "id": saved.id, "created": false, "url": "https://example.com/kept" })
    );
    let bookmark = Bookmark::query().with(Bookmark::tags).find_or_fail(saved.id).await?;
    assert_eq!(bookmark.title, "Mine");
    assert_eq!(bookmark.notes, "");
    assert!(!bookmark.unread);
    let mut tags: Vec<&str> = bookmark.tags.iter().map(|tag| tag.name.as_str()).collect();
    tags.sort_unstable();
    assert_eq!(tags, ["extra", "mine"]);

    Ok(())
}

#[laravel::test]
async fn adding_what_is_not_a_link_is_refused(app: Application) {
    for url in ["", "example.com", "javascript:alert(1)", "ftp://example.com/file"] {
        assert_eq!(
            refusal(&app, "add_bookmark", json!({ "url": url })).await,
            "url: must be an http or https URL"
        );
    }
    app.assert_database_count("bookmarks", 0).await;
}

#[laravel::test]
async fn only_the_allowed_hosts_are_answered(app: Application) {
    let ping = json!({ "jsonrpc": "2.0", "id": 1, "method": "ping" });

    for host in ["localhost", "127.0.0.1:8080", "[::1]:8080", "LOCALHOST:3000"] {
        app.post("/mcp")
            .header("host", host)
            .json(ping.clone())
            .await
            .assert_ok();
    }
    for host in ["bookmarks.example.com", "evil.example.net", "localhost.example.net"] {
        app.post("/mcp")
            .header("host", host)
            .json(ping.clone())
            .await
            .assert_forbidden();
    }
}

#[laravel::test(app = mcp_on_another_host)]
async fn more_hosts_can_be_allowed(app: Application) {
    let ping = json!({ "jsonrpc": "2.0", "id": 1, "method": "ping" });

    for host in [
        "bookmarks.example.com",
        "BOOKMARKS.example.com:443",
        "[2001:db8::1]:8080",
        "localhost",
    ] {
        app.post("/mcp")
            .header("host", host)
            .json(ping.clone())
            .await
            .assert_ok();
    }
    app.post("/mcp")
        .header("host", "other.example.com")
        .json(ping)
        .await
        .assert_forbidden();
}

#[laravel::test]
async fn a_page_of_another_site_is_not_answered(app: Application) {
    let ping = json!({ "jsonrpc": "2.0", "id": 1, "method": "ping" });

    app.post("/mcp")
        .header("host", "localhost:8080")
        .header("origin", "http://localhost:8080")
        .json(ping.clone())
        .await
        .assert_ok();
    for origin in [
        "https://evil.example.net",
        "http://localhost:9999",
        "null",
        "http://localhost:8080/path",
    ] {
        app.post("/mcp")
            .header("host", "localhost:8080")
            .header("origin", origin)
            .json(ping.clone())
            .await
            .assert_forbidden();
    }
}

#[laravel::test]
async fn no_token_is_needed_but_one_that_is_sent_must_be_real(app: Application) -> laravel::Result<()> {
    let ping = json!({ "jsonrpc": "2.0", "id": 1, "method": "ping" });
    let token = tokens::create("agent").await?.plaintext;

    app.post("/mcp")
        .json(ping.clone())
        .await
        .assert_ok()
        .assert_header("cache-control", "no-store");
    app.post("/mcp").token(&token).json(ping.clone()).await.assert_ok();
    app.post("/mcp")
        .token("bk_not-a-token")
        .json(ping.clone())
        .await
        .assert_unauthorized();
    // A proxy's own credentials are not a token...
    app.post("/mcp")
        .header("authorization", "Basic dXNlcjpwYXNz")
        .json(ping)
        .await
        .assert_ok();

    Ok(())
}

#[laravel::test]
async fn only_post_is_served(app: Application) {
    app.get("/mcp").await.assert_method_not_allowed();
}
