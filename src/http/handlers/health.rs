use laravel::db;
use laravel::prelude::*;

pub async fn ready() -> Response {
    let response = match db::query!("SELECT 1").statement().await {
        Ok(_) => "ok\n".into_response(),
        Err(_) => "Database unavailable"
            .with_status(StatusCode::SERVICE_UNAVAILABLE)
            .into_response(),
    };

    response.with_header("cache-control", "no-store")
}
