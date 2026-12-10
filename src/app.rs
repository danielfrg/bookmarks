use laravel::foundation::ApplicationBuilder;
use laravel::http::middleware::LimitUploads;
use laravel::{Application, inertia};

use crate::config::bookmarks::Bookmarks;
use crate::http::middleware::{HandleInertiaRequests, referrer_policy, require_api_token};
use crate::routes;

laravel::db::migrations!(fn migrations = "database/migrations");

pub fn configure() -> ApplicationBuilder {
    Application::configure()
        .with_migrations(migrations())
        .with_schema(laravel::db::schema!("database/schema"))
        .with_config(|config, _| {
            // The framework's own name is its default; this app has one.
            if config.app.name == "Laravel" {
                "Bookmarks".clone_into(&mut config.app.name);
            }
        })
        .with_routing(|routing, config| {
            // Room for the largest archive allowed, plus the rest of the form...
            let megabytes = config.section::<Bookmarks>().max_upload_mb as usize + 1;

            routing
                .web(move |route| routes::web::routes(route, LimitUploads::megabytes(megabytes)))
                .api(move |route| routes::api::routes(route, LimitUploads::megabytes(megabytes)))
                .routes(routes::health::routes)
                .routes(routes::files::routes)
                .routes(routes::mcp::routes)
                .health("/healthz");
        })
        .with_middleware(|middleware, config| {
            middleware.trust_hosts(trusted_hosts(&config.app.url, config.section::<Bookmarks>()));

            middleware
                .append(referrer_policy)
                .web(|web| {
                    web.append(inertia::middleware(HandleInertiaRequests));
                })
                .api(|api| {
                    api.append(require_api_token);
                });
        })
}

/// The hosts the app answers to in production: its own address and subdomains, localhost (a
/// port-forward, a probe, an agent on the same machine), the other hosts it is reached at, and
/// the extra hosts MCP is reached at.
fn trusted_hosts(app_url: &str, config: &Bookmarks) -> Vec<String> {
    let mut hosts: Vec<String> = ["localhost", "127.0.0.1", "[::1]"].map(String::from).into();
    if let Some(host) = url::Url::parse(app_url)
        .ok()
        .and_then(|url| url.host_str().map(str::to_owned))
    {
        hosts.push(format!("*.{host}"));
        hosts.push(host);
    }
    hosts.extend(config.extra_hosts());
    hosts.extend(config.mcp_hosts());

    hosts
}

pub fn create() -> Application {
    configure().create()
}
