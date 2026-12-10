use app::services::capture::{CaptureError, capture};
use app::services::fetch::Fetcher;
use laravel::http::client;
use laravel::testing::prelude::*;

const PAGE: &str = r##"<!doctype html><html><head>
<meta charset="iso-8859-1"><meta http-equiv="Content-Type" content="text/html">
<base href="https://cdn.example.com/site/">
<title>Captured</title>
<link rel="stylesheet" href="css/main.css" media="screen">
<link rel="preload" href="font.woff2" as="font">
<link rel="icon" href="/favicon.ico">
<script src="app.js"></script><script>alert(1)</script>
</head><body onload="start()">
<noscript>enable js</noscript><iframe src="https://ads.example.net/"></iframe>
<p onclick="track()">Hello <a href="next.html">next</a> <a href="javascript:void(0)">js</a> <a href="#top">top</a></p>
<img src="img/logo.png" srcset="img/logo@2x.png 2x" alt="logo">
<img src="img/missing.png" alt="missing">
</body></html>"##;

#[laravel::test]
async fn a_page_is_made_self_contained_and_inert(_app: Application) -> laravel::Result<()> {
    let _http = client::fake()
        .with(
            "example.com/article",
            client::response()
                .header("content-type", "text/html; charset=utf-8")
                .body(PAGE.to_owned()),
        )
        .with(
            "cdn.example.com/site/css/main.css",
            client::response()
                .header("content-type", "text/css")
                .body("body{background:url(../bg.png)} .x{background:url('data:image/png;base64,AA==')}".to_owned()),
        )
        .with(
            "cdn.example.com/site/img/logo.png",
            client::response()
                .header("content-type", "image/png")
                .body(vec![0x89, b'P', b'N', b'G']),
        )
        .with("*", 404);

    let captured = capture(&Fetcher::new(false), "https://example.com/article").await?;
    let out = String::from_utf8(captured.body).unwrap();

    assert_eq!(captured.content_type, "text/html; charset=utf-8");
    assert!(
        out.contains("<meta charset=\"utf-8\"><!-- Basic capture of https://example.com/article at "),
        "{out}"
    );
    assert!(
        !out.contains("iso-8859-1") && !out.to_lowercase().contains("http-equiv"),
        "{out}"
    );
    for gone in [
        "<script",
        "alert(1)",
        "<noscript",
        "<iframe",
        "<base",
        "onload",
        "onclick",
        "javascript:",
        "preload",
    ] {
        assert!(!out.contains(gone), "{gone} should be gone:\n{out}");
    }
    assert!(
        out.contains("<style media=\"screen\">body{background:url(\"https://cdn.example.com/site/bg.png\")}"),
        "{out}"
    );
    assert!(out.contains("url('data:image/png;base64,AA==')"), "{out}");
    assert!(
        out.contains("<img src=\"data:image/png;base64,iVBORw==\" alt=\"logo\">"),
        "{out}"
    );
    assert!(
        out.contains("src=\"https://cdn.example.com/site/img/missing.png\""),
        "{out}"
    );
    assert!(out.contains("href=\"https://cdn.example.com/site/next.html\""), "{out}");
    assert!(out.contains("href=\"#top\""), "{out}");
    assert!(out.contains("href=\"https://cdn.example.com/favicon.ico\""), "{out}");
    assert!(
        out.contains("<title>Captured</title>") && out.contains("Hello"),
        "{out}"
    );

    Ok(())
}

#[laravel::test]
async fn a_pdf_is_kept_as_it_is(_app: Application) -> laravel::Result<()> {
    let _http = client::fake().with(
        "example.com/paper.pdf",
        client::response()
            .header("content-type", "application/pdf")
            .body(b"%PDF-1.4 body".to_vec()),
    );

    let captured = capture(&Fetcher::new(false), "https://example.com/paper.pdf").await?;

    assert_eq!(captured.content_type, "application/pdf");
    assert_eq!(captured.body, b"%PDF-1.4 body");

    Ok(())
}

#[laravel::test]
async fn pages_that_cannot_be_captured_say_why(_app: Application) {
    let _http = client::fake()
        .with("example.com/gone", 404)
        .with("example.com/down", 503)
        .with(
            "example.com/image.png",
            client::response()
                .header("content-type", "image/png")
                .body(vec![1, 2, 3]),
        );
    let fetcher = Fetcher::new(false);

    let kind = async |url: &str| {
        let error = capture(&fetcher, url).await.err().expect("an error");
        let capture_error = error.downcast_ref::<CaptureError>().expect("a capture error");
        (capture_error.to_string(), capture_error.is_permanent())
    };

    assert_eq!(
        kind("https://example.com/gone").await,
        ("the page answered with status 404".into(), true)
    );
    assert_eq!(
        kind("https://example.com/down").await,
        ("the page answered with status 503".into(), false)
    );
    assert_eq!(
        kind("https://example.com/image.png").await,
        ("the page's content type cannot be captured".into(), true)
    );
}
