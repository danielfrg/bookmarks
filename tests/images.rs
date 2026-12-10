use std::fs;
use std::path::PathBuf;

use app::testing::TEST_DATA_DIR;
use laravel::testing::prelude::*;

fn write(kind: &str, name: &str, contents: &[u8]) {
    let directory = PathBuf::from(TEST_DATA_DIR).join(kind);
    fs::create_dir_all(&directory).unwrap();
    fs::write(directory.join(name), contents).unwrap();
}

#[laravel::test]
async fn favicons_and_previews_are_served_as_untrusted_images(app: Application) {
    write("favicons", "example.com.png", &[0x89, b'P', b'N', b'G', 1, 2, 3]);
    write("previews", "abc123.jpg", &[0xFF, 0xD8, 0xFF, 0xE0, 1]);
    write(
        "favicons",
        "vector.svg",
        b"<?xml version=\"1.0\"?><svg xmlns=\"http://www.w3.org/2000/svg\"/>",
    );

    app.get("/favicons/example.com.png")
        .await
        .assert_ok()
        .assert_header("content-type", "image/png")
        .assert_header("x-content-type-options", "nosniff")
        .assert_header(
            "content-security-policy",
            "default-src 'none'; style-src 'unsafe-inline'; sandbox",
        )
        .assert_header("cache-control", "public, max-age=86400")
        .assert_header_missing("set-cookie");
    app.get("/previews/abc123.jpg")
        .await
        .assert_ok()
        .assert_header("content-type", "image/jpeg");
    app.get("/favicons/vector.svg")
        .await
        .assert_ok()
        .assert_header("content-type", "image/svg+xml");
}

#[laravel::test]
async fn only_plain_file_names_are_served(app: Application) {
    write("favicons", "ok.png", &[0x89, b'P', b'N', b'G']);
    write("favicons", ".hidden", b"secret");

    for path in [
        "/favicons/missing.png",
        "/favicons/.hidden",
        "/favicons/..%2Fpreviews%2Fx",
        "/favicons/a%2Fb.png",
        "/previews/ok.png",
        "/favicons/ok.png%00.txt",
    ] {
        app.get(path).await.assert_not_found();
    }
}
