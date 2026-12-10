use app::actions::tokens;
use laravel::http::Method;
use laravel::testing::TestRequest;
use laravel::testing::prelude::*;

/// A client of the JSON API: every request it makes carries a valid API token.
pub struct Api<'a> {
    app: &'a Application,
    pub token: String,
}

impl<'a> Api<'a> {
    pub async fn new(app: &'a Application) -> Self {
        let created = tokens::create("tests").await.expect("an API token is created");

        Self {
            app,
            token: created.plaintext,
        }
    }
}

impl MakesHttpRequests for Api<'_> {
    fn request(&self, method: Method, uri: impl AsRef<str>) -> TestRequest {
        self.app.request(method, uri).token(&self.token)
    }
}
