use crate::providers::resolve_host_alias;
use serde::ser::{SerializeMap, Serializer};
use serde::Serialize;
use std::fmt;

/// Errors returned by [`parse`].
#[derive(Debug, Clone, PartialEq, Eq)]
pub enum Error {
    /// The input is not a parseable URL.
    InvalidUrl(String),
    /// The scheme was not `llm`. Holds the scheme with trailing colon (e.g. `http:`).
    InvalidScheme(String),
}

impl fmt::Display for Error {
    fn fmt(&self, f: &mut fmt::Formatter<'_>) -> fmt::Result {
        match self {
            Error::InvalidUrl(s) => write!(f, "Invalid URL: {s}"),
            Error::InvalidScheme(s) => {
                write!(f, "Invalid scheme: expected \"llm://\", got \"{s}//\"")
            }
        }
    }
}

impl std::error::Error for Error {}

/// Insertion-ordered string map (query order is preserved; setting an existing key keeps its position).
#[derive(Debug, Clone, Default, PartialEq, Eq)]
pub struct Params(Vec<(String, String)>);

impl Params {
    pub fn new() -> Self {
        Self::default()
    }
    pub fn get(&self, key: &str) -> Option<&str> {
        self.0.iter().find(|(k, _)| k == key).map(|(_, v)| v.as_str())
    }
    pub fn contains_key(&self, key: &str) -> bool {
        self.get(key).is_some()
    }
    pub fn set(&mut self, key: impl Into<String>, value: impl Into<String>) {
        let (key, value) = (key.into(), value.into());
        match self.0.iter_mut().find(|(k, _)| *k == key) {
            Some(e) => e.1 = value,
            None => self.0.push((key, value)),
        }
    }
    pub fn iter(&self) -> impl Iterator<Item = (&str, &str)> {
        self.0.iter().map(|(k, v)| (k.as_str(), v.as_str()))
    }
    pub fn len(&self) -> usize {
        self.0.len()
    }
    pub fn is_empty(&self) -> bool {
        self.0.is_empty()
    }
}

impl<K: Into<String>, V: Into<String>> FromIterator<(K, V)> for Params {
    fn from_iter<I: IntoIterator<Item = (K, V)>>(iter: I) -> Self {
        let mut p = Params::new();
        for (k, v) in iter {
            p.set(k, v);
        }
        p
    }
}

impl Serialize for Params {
    fn serialize<S: Serializer>(&self, s: S) -> Result<S::Ok, S::Error> {
        let mut m = s.serialize_map(Some(self.0.len()))?;
        for (k, v) in &self.0 {
            m.serialize_entry(k, v)?;
        }
        m.end()
    }
}

/// A parsed LLM connection string.
#[derive(Debug, Clone, Default, PartialEq, Eq, Serialize)]
#[serde(rename_all = "camelCase")]
pub struct LlmConnectionConfig {
    /// The original connection string.
    pub raw: String,
    /// Provider API host (e.g. `api.openai.com`).
    pub host: String,
    /// Short alias that was expanded to `host`, if any.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub host_alias: Option<String>,
    pub model: String,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub label: Option<String>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub api_key: Option<String>,
    pub params: Params,
}


fn pct_encode(s: &str, extra: &str) -> String {
    let mut out = String::new();
    for &b in s.as_bytes() {
        if b < 0x20 || b > 0x7e || extra.as_bytes().contains(&b) {
            out.push_str(&format!("%{:02X}", b));
        } else {
            out.push(b as char);
        }
    }
    out
}

fn pct_decode(s: &str, plus_as_space: bool) -> String {
    let b = s.as_bytes();
    let mut out = Vec::with_capacity(b.len());
    let mut i = 0;
    while i < b.len() {
        match b[i] {
            b'+' if plus_as_space => out.push(b' '),
            b'%' if i + 2 < b.len() => {
                let h = (b[i + 1] as char).to_digit(16);
                let l = (b[i + 2] as char).to_digit(16);
                if let (Some(h), Some(l)) = (h, l) {
                    out.push((h * 16 + l) as u8);
                    i += 3;
                    continue;
                }
                out.push(b'%');
            }
            c => out.push(c),
        }
        i += 1;
    }
    String::from_utf8_lossy(&out).into_owned()
}

/// Parse `llm://[label[:apiKey]@]host/model[?key=value&...]`.
pub fn parse(connection_string: &str) -> Result<LlmConnectionConfig, Error> {
    let input = connection_string.trim_matches(|c: char| c <= ' ');
    let colon = input
        .find(':')
        .ok_or_else(|| Error::InvalidUrl(connection_string.to_string()))?;
    let scheme = &input[..colon];
    let valid = scheme.chars().next().is_some_and(|c| c.is_ascii_alphabetic())
        && scheme
            .chars()
            .all(|c| c.is_ascii_alphanumeric() || matches!(c, '+' | '-' | '.'));
    if !valid {
        return Err(Error::InvalidUrl(connection_string.to_string()));
    }
    let scheme = scheme.to_ascii_lowercase();
    if scheme != "llm" {
        return Err(Error::InvalidScheme(format!("{scheme}:")));
    }
    let rest = &input[colon + 1..];
    let rest = rest.split('#').next().unwrap_or("");
    let (before_query, query) = match rest.split_once('?') {
        Some((a, q)) => (a, q),
        None => (rest, ""),
    };
    let (authority, path) = match before_query.strip_prefix("//") {
        Some(r) => match r.find('/') {
            Some(i) => (&r[..i], &r[i..]),
            None => (r, ""),
        },
        None => ("", before_query),
    };
    let (userinfo, hostport) = match authority.rfind('@') {
        Some(i) => (Some(&authority[..i]), &authority[i + 1..]),
        None => (None, authority),
    };
    let userinfo_set = " \"<>`#?{}/:;=@[\\]^|";
    let (mut username, mut password) = (String::new(), String::new());
    if let Some(u) = userinfo {
        match u.split_once(':') {
            Some((n, p)) => {
                username = pct_encode(n, userinfo_set);
                password = pct_encode(p, userinfo_set);
            }
            None => username = pct_encode(u, userinfo_set),
        }
    }
    let url_host = pct_encode(hostport, "");
    let url_host = url_host.strip_suffix(':').unwrap_or(&url_host).to_string();

    let r = resolve_host_alias(&url_host);
    let pathname = pct_encode(path, " \"<>`{}");
    let model = pathname.strip_prefix('/').unwrap_or(&pathname).to_string();

    let mut params = Params::new();
    for pair in query.split('&') {
        if pair.is_empty() {
            continue;
        }
        let (k, v) = pair.split_once('=').unwrap_or((pair, ""));
        params.set(pct_decode(k, true), pct_decode(v, true));
    }

    Ok(LlmConnectionConfig {
        raw: connection_string.to_string(),
        host: r.host,
        host_alias: r.alias,
        model,
        label: (!username.is_empty()).then_some(username),
        api_key: (!password.is_empty()).then_some(password),
        params,
    })
}

fn form_encode(s: &str) -> String {
    let mut out = String::new();
    for &b in s.as_bytes() {
        match b {
            b'*' | b'-' | b'.' | b'_' => out.push(b as char),
            b if b.is_ascii_alphanumeric() => out.push(b as char),
            b' ' => out.push('+'),
            b => out.push_str(&format!("%{:02X}", b)),
        }
    }
    out
}

/// Build a connection string from a config (the `raw` field is ignored).
pub fn build(config: &LlmConnectionConfig) -> String {
    let host = resolve_host_alias(&config.host).host;
    let label = config.label.as_deref().unwrap_or("");
    let key = config.api_key.as_deref().unwrap_or("");
    let auth = if !label.is_empty() || !key.is_empty() {
        let k = if key.is_empty() { String::new() } else { format!(":{key}") };
        format!("{label}{k}@")
    } else {
        String::new()
    };
    let query = config
        .params
        .iter()
        .map(|(k, v)| format!("{}={}", form_encode(k), form_encode(v)))
        .collect::<Vec<_>>()
        .join("&");
    let qs = if query.is_empty() { String::new() } else { format!("?{query}") };
    format!("llm://{auth}{host}/{}{qs}", config.model)
}
