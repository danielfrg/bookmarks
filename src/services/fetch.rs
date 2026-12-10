//! The server's HTTP client for pages it is asked to look at. Every address it connects to must be
//! public: a bookmark's URL comes from outside and must not reach the server's own network.

use std::net::{IpAddr, Ipv4Addr, Ipv6Addr, SocketAddr};
use std::sync::Arc;

use laravel::config::Section;
use laravel::container::singleton;
use laravel::http::client::reqwest::dns::{Addrs, Name, Resolve, Resolving};
use laravel::http::client::reqwest::redirect::Policy;
use laravel::http::client::{Client, reqwest};
use laravel::prelude::*;

use crate::config::bookmarks::Bookmarks;

/// A current desktop Chrome user agent.
const USER_AGENT: &str = "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 \
    (KHTML, like Gecko) Chrome/141.0.0.0 Safari/537.36";
const MAX_REDIRECTS: usize = 10;

pub struct Fetcher {
    http: Client,
    allow_private: bool,
}

pub struct Fetched {
    /// After redirects.
    pub final_url: String,
    pub content_type: String,
    pub status: u16,
    pub body: Vec<u8>,
    /// The body was longer than asked for and was cut.
    pub truncated: bool,
}

impl Fetched {
    pub const fn is_success(&self) -> bool {
        self.status >= 200 && self.status <= 299
    }

    /// The lower-case media type, without parameters.
    pub fn media_type(&self) -> String {
        self.content_type
            .split(';')
            .next()
            .unwrap_or_default()
            .trim()
            .to_lowercase()
    }
}

#[derive(Debug, thiserror::Error)]
#[error("the address is not allowed")]
pub struct BlockedAddress;

#[singleton]
async fn fetcher(config: Section<Bookmarks>) -> laravel::Result<Fetcher> {
    Ok(Fetcher::new(config.allow_private_fetch))
}

impl Fetcher {
    pub fn new(allow_private: bool) -> Self {
        let http = Client::new()
            .timeout(30.seconds())
            .connect_timeout(10.seconds())
            .user_agent(USER_AGENT)
            .configure_transport(move |transport| {
                // A proxy would hide the address being connected to...
                let transport = transport.no_proxy().redirect(redirects(allow_private));
                if allow_private {
                    transport
                } else {
                    transport.dns_resolver(Arc::new(PublicResolver))
                }
            });

        Self { http, allow_private }
    }

    /// Fetches `url` (http or https) and keeps at most `max_bytes` of the body. A status outside
    /// 2xx is returned, not treated as an error.
    pub async fn get(&self, url: &str, max_bytes: usize) -> laravel::Result<Fetched> {
        let parsed = url::Url::parse(url).map_err(|_| laravel::Error::msg("the URL is not valid"))?;
        if !matches!(parsed.scheme(), "http" | "https") {
            return Err(laravel::Error::msg("the URL scheme is not supported"));
        }
        if !self.allow_private && !host_is_public(&parsed) {
            return Err(BlockedAddress.into());
        }

        let response = self.http.get(url).header("accept", "*/*").await?;

        let body = response.bytes();
        let truncated = body.len() > max_bytes;

        Ok(Fetched {
            final_url: response.url().to_string(),
            content_type: response.header("content-type").unwrap_or_default().to_owned(),
            status: response.status().as_u16(),
            body: body[..body.len().min(max_bytes)].to_vec(),
            truncated,
        })
    }
}

fn redirects(allow_private: bool) -> Policy {
    Policy::custom(move |attempt| {
        if attempt.previous().len() >= MAX_REDIRECTS {
            return attempt.error("too many redirects");
        }
        if !matches!(attempt.url().scheme(), "http" | "https") {
            return attempt.error("redirect to an unsupported scheme");
        }
        if !allow_private && !host_is_public(attempt.url()) {
            return attempt.error(BlockedAddress);
        }

        attempt.follow()
    })
}

/// Names are checked when they resolve; an address written in the URL is checked here.
fn host_is_public(url: &reqwest::Url) -> bool {
    match url.host() {
        Some(url::Host::Ipv4(address)) => is_public(IpAddr::V4(address)),
        Some(url::Host::Ipv6(address)) => is_public(IpAddr::V6(address)),
        Some(url::Host::Domain(name)) => !name.eq_ignore_ascii_case("localhost"),
        None => false,
    }
}

/// Resolves names with the system resolver and drops every address that is not public, so a name
/// that points inside the network cannot be connected to.
struct PublicResolver;

impl Resolve for PublicResolver {
    fn resolve(&self, name: Name) -> Resolving {
        Box::pin(async move {
            let resolved = tokio::net::lookup_host((name.as_str(), 0)).await?;
            let public: Vec<SocketAddr> = resolved.filter(|address| is_public(address.ip())).collect();
            if public.is_empty() {
                return Err(BlockedAddress.into());
            }

            Ok(Box::new(public.into_iter()) as Addrs)
        })
    }
}

/// Whether `address` is a globally routable unicast address.
pub fn is_public(address: IpAddr) -> bool {
    match address {
        IpAddr::V4(v4) => is_public_v4(v4),
        IpAddr::V6(v6) => match v6.to_ipv4_mapped() {
            Some(v4) => is_public_v4(v4),
            None => is_public_v6(v6),
        },
    }
}

fn is_public_v4(address: Ipv4Addr) -> bool {
    let [a, b, c, _] = address.octets();

    !(a == 0
        || a == 10
        || a == 127
        || (a == 100 && (64..=127).contains(&b))
        || (a == 169 && b == 254)
        || (a == 172 && (16..=31).contains(&b))
        || (a == 192 && b == 168)
        || (a == 192 && b == 0 && c == 0)
        || (a == 198 && (18..=19).contains(&b))
        || a >= 224)
}

fn is_public_v6(address: Ipv6Addr) -> bool {
    let segments = address.segments();

    !(address.is_unspecified()
        || address.is_loopback()
        || (segments[0] & 0xfe00) == 0xfc00
        || (segments[0] & 0xffc0) == 0xfe80
        || (segments[0] & 0xff00) == 0xff00
        || (segments[0] == 0x0064 && segments[1] == 0xff9b && segments[2..6] == [0, 0, 0, 0])
        || segments[0] == 0x2002
        || (segments[0] == 0x2001 && segments[1] == 0))
}
