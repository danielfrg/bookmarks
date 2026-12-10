use std::net::IpAddr;

use app::services::fetch::{BlockedAddress, Fetcher, is_public};
use app::services::metadata;
use laravel::http::client;
use laravel::testing::prelude::*;

#[test]
fn only_globally_routable_addresses_are_public() {
    let private = [
        "0.0.0.0",
        "10.1.2.3",
        "100.64.0.1",
        "127.0.0.1",
        "169.254.169.254",
        "172.16.0.1",
        "172.31.255.255",
        "192.168.1.1",
        "192.0.0.1",
        "198.18.0.1",
        "224.0.0.1",
        "255.255.255.255",
        "::",
        "::1",
        "fc00::1",
        "fd12:3456::1",
        "fe80::1",
        "ff02::1",
        "::ffff:127.0.0.1",
        "::ffff:10.0.0.1",
        "64:ff9b::a00:1",
        "2002:a00:1::",
        "2001:0:1::",
    ];
    for address in private {
        assert!(
            !is_public(address.parse::<IpAddr>().unwrap()),
            "{address} must not be public"
        );
    }

    let public = [
        "93.184.215.14",
        "8.8.8.8",
        "172.32.0.1",
        "100.128.0.1",
        "198.20.0.1",
        "2606:4700:4700::1111",
        "::ffff:8.8.8.8",
    ];
    for address in public {
        assert!(
            is_public(address.parse::<IpAddr>().unwrap()),
            "{address} must be public"
        );
    }
}

#[laravel::test]
async fn addresses_inside_the_network_are_refused(_app: Application) {
    let http = client::fake();
    let fetcher = Fetcher::new(false);

    for url in [
        "http://127.0.0.1/",
        "http://127.0.0.1:8080/admin",
        "http://10.0.0.5/",
        "http://192.168.1.1/router",
        "http://169.254.169.254/latest/meta-data/",
        "http://[::1]/",
        "http://[fd00::1]/",
        "http://localhost/",
        "http://LOCALHOST:3000/",
        "http://0.0.0.0/",
        "http://2130706433/",
    ] {
        let error = fetcher
            .get(url, 1024)
            .await
            .err()
            .unwrap_or_else(|| panic!("{url} was fetched"));
        assert!(error.is::<BlockedAddress>(), "{url}: {error}");
    }
    for url in [
        "ftp://example.com/file",
        "file:///etc/passwd",
        "javascript:alert(1)",
        "not a url",
    ] {
        assert!(fetcher.get(url, 1024).await.is_err(), "{url}");
    }

    http.assert_nothing_sent();
}

#[laravel::test]
async fn private_addresses_can_be_allowed_for_development(_app: Application) {
    let _http = client::fake().with("127.0.0.1*", "local");

    let fetched = Fetcher::new(true).get("http://127.0.0.1:8080/", 1024).await.unwrap();

    assert_eq!(fetched.body, b"local");
}

#[laravel::test]
async fn a_fetch_reports_status_type_and_truncation(_app: Application) {
    let _http = client::fake()
        .with(
            "example.com/page",
            client::response()
                .status(200)
                .header("content-type", "Text/HTML; charset=UTF-8")
                .body("0123456789"),
        )
        .with("example.com/missing", 404);
    let fetcher = Fetcher::new(false);

    let page = fetcher.get("https://example.com/page", 4).await.unwrap();
    assert!(page.is_success());
    assert_eq!(page.media_type(), "text/html");
    assert_eq!(page.body, b"0123");
    assert!(page.truncated);

    let whole = fetcher.get("https://example.com/page", 10).await.unwrap();
    assert!(!whole.truncated);

    let missing = fetcher.get("https://example.com/missing", 10).await.unwrap();
    assert_eq!(missing.status, 404);
    assert!(!missing.is_success());
}

#[test]
fn metadata_comes_from_the_head() {
    let html = r#"<html><head>
        <title>  Page
            title </title>
        <meta name="Description" content=" The description ">
        <meta property="og:description" content="OG description">
        <meta property="og:image" content="/img/cover.png">
        <meta property="og:image" content="/img/second.png">
        </head><body><title>Not this</title><meta name="description" content="nor this"></body></html>"#;

    let found = metadata::parse(html, "https://example.com/blog/post");

    assert_eq!(found.title, "Page title");
    assert_eq!(found.description, "The description");
    assert_eq!(found.preview_image_url, "https://example.com/img/cover.png");
}

#[test]
fn the_og_description_is_the_fallback() {
    let html = r#"<head><meta name="og:description" content="From OG"><meta property="og:image" content="https://cdn.example.net/a.jpg"></head>"#;

    let found = metadata::parse(html, "https://example.com/");

    assert_eq!(found.title, "");
    assert_eq!(found.description, "From OG");
    assert_eq!(found.preview_image_url, "https://cdn.example.net/a.jpg");
    assert_eq!(
        metadata::parse("", "https://example.com/"),
        metadata::Metadata::default()
    );
}
