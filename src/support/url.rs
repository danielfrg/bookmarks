pub const MAX_URL_LENGTH: usize = 2048;

/// Whether a bookmark can have this URL: http or https, with a host, and not over-long.
pub fn is_valid(raw: &str) -> bool {
    let trimmed = raw.trim();

    trimmed.len() <= MAX_URL_LENGTH
        && url::Url::parse(trimmed).is_ok_and(|url| {
            matches!(url.scheme(), "http" | "https") && url.host_str().is_some_and(|host| !host.is_empty())
        })
}

/// Normalizes a URL for duplicate detection: lower-case scheme and host, keep userinfo and an
/// explicit port, strip trailing slashes from the path, sort query pairs by (key, value) and
/// re-encode them, keep the fragment. Input that cannot be parsed is returned trimmed.
///
/// The rules mirror Python's `urllib.parse`, which is what existing bookmarks were de-duplicated with.
pub fn normalize(raw: &str) -> String {
    let trimmed = raw.trim();
    if trimmed.is_empty() {
        return String::new();
    }

    let parts = Parts::split(trimmed);

    let mut netloc = parts.hostname.to_lowercase();
    if !parts.port.is_empty() {
        match parts.port.parse::<i64>() {
            Ok(0) => {}
            Ok(port) if (1..=65535).contains(&port) => netloc.push_str(&format!(":{port}")),
            _ => return trimmed.to_owned(),
        }
    }
    if let Some(auth) = authority(&parts.userinfo) {
        netloc = format!("{auth}@{netloc}");
    }

    let mut out = parts.path.trim_end_matches('/').to_owned();
    if !parts.params.is_empty() {
        out.push(';');
        out.push_str(&parts.params);
    }
    let scheme_uses_netloc = !parts.scheme.is_empty() && USES_NETLOC.contains(&parts.scheme.as_str());
    if !netloc.is_empty() || (scheme_uses_netloc && !out.starts_with("//")) {
        if !out.is_empty() && !out.starts_with('/') {
            out.insert(0, '/');
        }
        out = format!("//{netloc}{out}");
    }
    if !parts.scheme.is_empty() {
        out = format!("{}:{out}", parts.scheme);
    }
    let query = sorted_query(&parts.query);
    if !query.is_empty() {
        out.push('?');
        out.push_str(&query);
    }
    if !parts.fragment.is_empty() {
        out.push('#');
        out.push_str(&parts.fragment);
    }

    out
}

// Schemes for which Python's urlunparse always emits "//"...
const USES_NETLOC: [&str; 24] = [
    "ftp", "http", "gopher", "nntp", "telnet", "imap", "wais", "file", "mms", "https", "shttp", "snews", "prospero",
    "rtsp", "rtspu", "rsync", "svn", "svn+ssh", "sftp", "nfs", "git", "git+ssh", "ws", "wss",
];

/// The raw (not percent-decoded) components of a URL, as Python's `urlparse` splits them.
#[derive(Default)]
struct Parts {
    scheme: String,
    userinfo: String,
    hostname: String,
    port: String,
    path: String,
    params: String,
    query: String,
    fragment: String,
}

impl Parts {
    fn split(url: &str) -> Self {
        let mut parts = Self::default();
        let cleaned = url.replace(['\t', '\r', '\n'], "");
        let mut rest = cleaned.as_str();

        if let Some(colon) = rest.find(':')
            && colon > 0
            && is_scheme(&rest[..colon])
        {
            parts.scheme = rest[..colon].to_lowercase();
            rest = &rest[colon + 1..];
        }

        let mut netloc = "";
        if let Some(after_slashes) = rest.strip_prefix("//") {
            let end = after_slashes.find(['/', '?', '#']).unwrap_or(after_slashes.len());
            (netloc, rest) = after_slashes.split_at(end);
        }

        if let Some((before, fragment)) = rest.split_once('#') {
            parts.fragment = fragment.to_owned();
            rest = before;
        }
        if let Some((before, query)) = rest.split_once('?') {
            parts.query = query.to_owned();
            rest = before;
        }
        let last_segment = rest.rfind('/').map_or(0, |slash| slash + 1);
        if let Some(semicolon) = rest[last_segment..].find(';') {
            parts.params = rest[last_segment + semicolon + 1..].to_owned();
            rest = &rest[..last_segment + semicolon];
        }
        parts.path = rest.to_owned();

        let mut host = netloc;
        if let Some((userinfo, after)) = netloc.rsplit_once('@') {
            parts.userinfo = userinfo.to_owned();
            host = after;
        }
        if host.starts_with('[')
            && let Some(bracket) = host.find(']')
        {
            parts.hostname = host[..=bracket].to_owned();
            if let Some(port) = host[bracket + 1..].strip_prefix(':') {
                parts.port = port.to_owned();
            }
            return parts;
        }
        if let Some((name, port)) = host.rsplit_once(':') {
            parts.port = port.to_owned();
            host = name;
        }
        parts.hostname = host.to_owned();

        parts
    }
}

fn is_scheme(candidate: &str) -> bool {
    !candidate.is_empty()
        && candidate.chars().enumerate().all(|(index, c)| {
            c.is_ascii_alphabetic() || (index > 0 && (c.is_ascii_digit() || matches!(c, '+' | '-' | '.')))
        })
}

fn authority(userinfo: &str) -> Option<String> {
    let (user, password) = userinfo.split_once(':').unwrap_or((userinfo, ""));
    if user.is_empty() {
        return None;
    }
    if password.is_empty() {
        return Some(user.to_owned());
    }

    Some(format!("{user}:{password}"))
}

fn sorted_query(query: &str) -> String {
    let mut pairs: Vec<(String, String)> = query
        .split('&')
        .filter(|piece| !piece.is_empty())
        .map(|piece| {
            let (key, value) = piece.split_once('=').unwrap_or((piece, ""));
            (unquote_plus(key), unquote_plus(value))
        })
        .collect();
    pairs.sort();

    pairs
        .iter()
        .map(|(key, value)| format!("{}={}", quote(key), quote(value)))
        .collect::<Vec<_>>()
        .join("&")
}

/// Mirrors `urllib.parse.unquote_plus`: `+` is a space, `%XX` is a byte, invalid UTF-8 becomes U+FFFD.
fn unquote_plus(encoded: &str) -> String {
    let spaced = encoded.replace('+', " ");
    if !spaced.contains('%') {
        return spaced;
    }

    let bytes = spaced.as_bytes();
    let mut decoded = Vec::with_capacity(bytes.len());
    let mut index = 0;
    while index < bytes.len() {
        if bytes[index] == b'%'
            && index + 2 < bytes.len()
            && let Some(byte) = hex_byte(bytes[index + 1], bytes[index + 2])
        {
            decoded.push(byte);
            index += 3;
            continue;
        }
        decoded.push(bytes[index]);
        index += 1;
    }

    to_valid_utf8(&decoded)
}

fn hex_byte(high: u8, low: u8) -> Option<u8> {
    let high = (high as char).to_digit(16)?;
    let low = (low as char).to_digit(16)?;

    Some((high * 16 + low) as u8)
}

fn to_valid_utf8(bytes: &[u8]) -> String {
    let mut text = String::with_capacity(bytes.len());
    let mut in_invalid_run = false;
    for chunk in bytes.utf8_chunks() {
        if !chunk.valid().is_empty() {
            in_invalid_run = false;
            text.push_str(chunk.valid());
        }
        if !chunk.invalid().is_empty() && !in_invalid_run {
            in_invalid_run = true;
            text.push(char::REPLACEMENT_CHARACTER);
        }
    }

    text
}

/// Mirrors `urllib.parse.quote(s, safe="")`.
fn quote(text: &str) -> String {
    let mut quoted = String::with_capacity(text.len());
    for byte in text.bytes() {
        if byte.is_ascii_alphanumeric() || matches!(byte, b'_' | b'.' | b'-' | b'~') {
            quoted.push(byte as char);
        } else {
            quoted.push_str(&format!("%{byte:02X}"));
        }
    }

    quoted
}
