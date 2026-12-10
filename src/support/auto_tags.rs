//! Auto-tagging rules: one per line, `<url-pattern> <tag> [<tag>...]`, with `#` comments.

/// The tags of every rule whose pattern matches `url`, as written (not normalized).
///
/// A pattern's host matches itself and its subdomains, its path and fragment are prefixes, and
/// each of its query parameters must be in the URL (a parameter without a value matches any
/// value). Nothing is case-sensitive.
pub fn auto_tags(rules: &str, url: &str) -> Vec<String> {
    let url = url.to_lowercase();
    let Some((_, address)) = url.split_once("://") else {
        return Vec::new();
    };
    let url = Parts::of(address);
    if url.host.is_empty() {
        return Vec::new();
    }

    let rules = rules.to_lowercase();
    let mut tags = Vec::new();
    for line in rules.lines() {
        let line = line.trim();
        if line.starts_with('#') {
            continue;
        }
        let mut words = without_comment(line).split_whitespace();
        let Some(pattern) = words.next() else {
            continue;
        };
        let rule_tags: Vec<&str> = words.collect();
        if rule_tags.is_empty() {
            continue;
        }

        let pattern = pattern
            .strip_prefix("https://")
            .or_else(|| pattern.strip_prefix("http://"))
            .unwrap_or(pattern);
        if Parts::of(pattern).matches(&url) {
            tags.extend(rule_tags.into_iter().map(str::to_owned));
        }
    }

    tags
}

/// A comment starts at a `#` that follows whitespace, so `example.com/#section` stays a pattern.
fn without_comment(line: &str) -> &str {
    let mut after_space = false;
    for (index, c) in line.char_indices() {
        if c == '#' && after_space {
            return &line[..index];
        }
        after_space = c.is_whitespace();
    }

    line
}

struct Parts<'a> {
    host: String,
    path: &'a str,
    query: &'a str,
    fragment: &'a str,
}

impl<'a> Parts<'a> {
    /// Splits an address that has no scheme: `host[:port][/path][?query][#fragment]`.
    fn of(rest: &'a str) -> Self {
        let (rest, fragment) = rest.split_once('#').unwrap_or((rest, ""));
        let (rest, query) = rest.split_once('?').unwrap_or((rest, ""));
        let (authority, path) = match rest.find('/') {
            Some(index) => rest.split_at(index),
            None => (rest, ""),
        };

        Self {
            host: host(authority),
            path,
            query,
            fragment,
        }
    }

    fn matches(&self, url: &Parts<'_>) -> bool {
        !self.host.is_empty()
            && (url.host == self.host || url.host.ends_with(&format!(".{}", self.host)))
            && url.path.starts_with(self.path)
            && url.fragment.starts_with(self.fragment)
            && parameters(self.query).all(|(name, value)| {
                parameters(url.query)
                    .any(|(have, have_value)| have == name && (value.is_empty() || have_value == value))
            })
    }
}

/// The host without user info and port, in its ASCII form so `bücher.example` and its punycode
/// spelling are the same host.
fn host(authority: &str) -> String {
    let host = authority.rsplit_once('@').map_or(authority, |(_, host)| host);
    let host = match host.rsplit_once(':') {
        Some((name, port)) if port.chars().all(|c| c.is_ascii_digit()) => name,
        _ => host,
    };

    idna::domain_to_ascii(host).unwrap_or_else(|_| host.to_owned())
}

fn parameters(query: &str) -> impl Iterator<Item = (String, String)> {
    url::form_urlencoded::parse(query.as_bytes()).map(|(name, value)| (name.into_owned(), value.into_owned()))
}
