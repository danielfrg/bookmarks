use laravel::testing::prelude::*;

#[laravel::test]
async fn healthz_reports_the_app_is_up(app: Application) {
    app.get("/healthz").await.assert_ok();
}

#[laravel::test]
async fn readyz_checks_the_database(app: Application) {
    app.get("/readyz")
        .await
        .assert_ok()
        .assert_see("ok")
        .assert_header("cache-control", "no-store");
}

#[laravel::test]
async fn health_checks_do_not_start_a_session(app: Application) {
    app.get("/healthz").await.assert_header_missing("set-cookie");
    app.get("/readyz").await.assert_header_missing("set-cookie");
}

#[laravel::test]
async fn responses_keep_the_referrer_from_other_sites(app: Application) {
    app.get("/readyz").await.assert_header("referrer-policy", "same-origin");
    app.get("/missing")
        .await
        .assert_header("referrer-policy", "same-origin");
}
