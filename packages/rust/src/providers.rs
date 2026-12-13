use serde_json::Value;
use std::collections::HashMap;
use std::sync::OnceLock;

const DATA_JSON: &str = include_str!("../data/data.json");

#[derive(Debug, Clone)]
pub(crate) struct ParamSpec {
    pub ty: String,
    pub min: Option<f64>,
    pub max: Option<f64>,
    pub values: Option<Vec<String>>,
}

#[derive(Debug, Clone)]
pub(crate) struct ProviderDef {
    /// canonical -> provider-specific, in declaration order.
    pub params: Vec<(String, String)>,
    pub specs: HashMap<String, ParamSpec>,
    pub cache_value: Option<String>,
    pub cache_ttls: Option<Vec<String>>,
}

impl ProviderDef {
    pub fn param(&self, canonical: &str) -> Option<&str> {
        self.params
            .iter()
            .find(|(k, _)| k == canonical)
            .map(|(_, v)| v.as_str())
    }
}

pub(crate) struct Data {
    pub host_aliases: HashMap<String, String>,
    pub param_aliases: HashMap<String, String>,
    pub providers: Vec<(String, ProviderDef)>,
    pub reasoning_unsupported: Vec<String>,
}

impl Data {
    pub fn def(&self, provider: &str) -> Option<&ProviderDef> {
        self.providers
            .iter()
            .find(|(k, _)| k == provider)
            .map(|(_, d)| d)
    }
    /// Returns the `'static` provider name stored in the data for `name`.
    pub fn provider_name(&self, name: &str) -> Option<&str> {
        self.providers
            .iter()
            .find(|(k, _)| k == name)
            .map(|(k, _)| k.as_str())
    }
}

fn str_map(v: &Value) -> HashMap<String, String> {
    v.as_object()
        .unwrap()
        .iter()
        .map(|(k, v)| (k.clone(), v.as_str().unwrap().to_string()))
        .collect()
}

pub(crate) fn data() -> &'static Data {
    static D: OnceLock<Data> = OnceLock::new();
    D.get_or_init(|| {
        let v: Value = serde_json::from_str(DATA_JSON).expect("valid data.json");
        let providers = v["providerDefinitions"]
            .as_object()
            .unwrap()
            .iter()
            .map(|(name, def)| {
                let params = def["params"]
                    .as_object()
                    .unwrap()
                    .iter()
                    .map(|(k, v)| (k.clone(), v.as_str().unwrap().to_string()))
                    .collect();
                let specs = def["specs"]
                    .as_object()
                    .unwrap()
                    .iter()
                    .map(|(k, s)| {
                        (
                            k.clone(),
                            ParamSpec {
                                ty: s["type"].as_str().unwrap().to_string(),
                                min: s.get("min").and_then(Value::as_f64),
                                max: s.get("max").and_then(Value::as_f64),
                                values: s.get("values").and_then(Value::as_array).map(|a| {
                                    a.iter().map(|x| x.as_str().unwrap().to_string()).collect()
                                }),
                            },
                        )
                    })
                    .collect();
                (
                    name.clone(),
                    ProviderDef {
                        params,
                        specs,
                        cache_value: def.get("cacheValue").and_then(Value::as_str).map(String::from),
                        cache_ttls: def.get("cacheTtls").and_then(Value::as_array).map(|a| {
                            a.iter().map(|x| x.as_str().unwrap().to_string()).collect()
                        }),
                    },
                )
            })
            .collect();
        Data {
            host_aliases: str_map(&v["hostAliases"]),
            param_aliases: str_map(&v["paramAliases"]),
            providers,
            reasoning_unsupported: v["reasoningModelUnsupported"]
                .as_array()
                .unwrap()
                .iter()
                .map(|x| x.as_str().unwrap().to_string())
                .collect(),
        }
    })
}

/// Result of [`resolve_host_alias`].
#[derive(Debug, Clone, PartialEq, Eq)]
pub struct HostResolution {
    pub host: String,
    pub alias: Option<String>,
}

fn normalize_host_value(value: &str) -> String {
    let t = crate::jsnum::js_trim(value);
    if t.is_empty() {
        return String::new();
    }
    if let Some(i) = t.find("://") {
        let rest = &t[i + 3..];
        let end = rest.find(['/', '?', '#']).unwrap_or(rest.len());
        return rest[..end].to_string();
    }
    let t = t.strip_prefix("//").unwrap_or(t);
    t.split('/').next().unwrap_or(t).to_string()
}

/// Resolve short host aliases (`openai`, `anthropic`, ...) to hostnames. Honors the
/// `LLM_STRINGS_<ALIAS>_HOST` / `LLM_STRINGS_HOST_<ALIAS>` environment overrides.
pub fn resolve_host_alias(host: &str) -> HostResolution {
    let key = host.to_lowercase();
    let Some(default) = data().host_aliases.get(&key) else {
        return HostResolution { host: host.to_string(), alias: None };
    };
    let upper = key.to_uppercase();
    let over = std::env::var(format!("LLM_STRINGS_{upper}_HOST"))
        .or_else(|_| std::env::var(format!("LLM_STRINGS_HOST_{upper}")))
        .ok();
    let chosen = match &over {
        Some(o) if !crate::jsnum::js_trim(o).is_empty() => o.as_str(),
        _ => default.as_str(),
    };
    HostResolution { host: normalize_host_value(chosen), alias: Some(key) }
}

/// Provider for a host alias, if the alias names (or maps to) a provider.
pub fn provider_from_host_alias(alias: &str) -> Option<&'static str> {
    let a = alias.to_lowercase();
    if let Some(p) = data().provider_name(&a) {
        return Some(p);
    }
    let name = match a.as_str() {
        "aistudio" => "google",
        "vertex" => "google-vertex",
        "grok" => "xai",
        "bfl" => "black-forest-labs",
        "moonshot" => "moonshotai",
        "alibaba" | "alibabacloud" | "dashscope" => "alibaba",
        "togetherai" => "together",
        "fireworksai" => "fireworks",
        _ => return None,
    };
    data().provider_name(name)
}

fn canonical_host_name(host: &str) -> String {
    normalize_host_value(host)
        .to_lowercase()
        .split(':')
        .next()
        .unwrap_or("")
        .to_string()
}

fn host_matches(host: &str, domains: &[&str]) -> bool {
    domains
        .iter()
        .any(|d| host == *d || host.ends_with(&format!(".{d}")))
}
fn host_has_label(host: &str, labels: &[&str]) -> bool {
    host.split('.').any(|l| labels.contains(&l))
}
fn host_has_label_prefix(host: &str, prefixes: &[&str]) -> bool {
    host.split('.').any(|l| prefixes.iter().any(|p| l.starts_with(p)))
}

fn model_leaf_name(model: &str) -> String {
    let n = model.trim().to_lowercase();
    match n.rfind('/') {
        Some(i) => n[i + 1..].to_string(),
        None => n,
    }
}

/// Whether `model` (leaf name, case-insensitive) is `family` or `family-*` / `family.*`.
pub fn model_matches_family(model: &str, family: &str) -> bool {
    let name = model_leaf_name(model);
    let fam = family.trim().to_lowercase();
    if name.is_empty() || fam.is_empty() {
        return false;
    }
    if name == fam {
        return true;
    }
    name.starts_with(&fam) && matches!(name.as_bytes().get(fam.len()), Some(b'-' | b'.'))
}

/// Detect the provider from a hostname.
pub fn detect_provider(host: &str) -> Option<&'static str> {
    let host = canonical_host_name(host);
    let h = host.as_str();
    let m = |d: &[&str]| host_matches(h, d);
    if m(&["openrouter", "openrouter.ai"]) {
        return Some("openrouter");
    }
    if m(&["vercel", "gateway.ai.vercel.app", "gateway.ai.vercel.sh"]) {
        return Some("vercel");
    }
    if m(&["bedrock", "amazonaws.com"])
        || host_has_label_prefix(h, &["bedrock"])
        || (h.ends_with(".api.aws") && host_has_label_prefix(h, &["bedrock-mantle"]))
    {
        return Some("bedrock");
    }
    if m(&["aiplatform.googleapis.com"]) {
        return Some("google-vertex");
    }
    let table: &[(&[&str], &'static str)] = &[
        (&["xai", "x.ai", "api.x.ai"], "xai"),
        (&["minimax", "api.minimax.io"], "minimax"),
        (&["cloudflare", "api.cloudflare.com"], "cloudflare"),
        (&["meta", "meta.ai", "api.meta.ai"], "meta"),
        (&["groq", "groq.com", "api.groq.com"], "groq"),
        (&["fal", "fal.run", "fal.ai"], "fal"),
        (&["deepinfra", "deepinfra.com"], "deepinfra"),
        (&["bfl", "bfl.ai", "api.bfl.ai"], "black-forest-labs"),
        (&["together", "together.xyz"], "together"),
        (&["fireworks", "fireworks.ai"], "fireworks"),
        (&["deepseek", "deepseek.com"], "deepseek"),
        (&["zai", "z.ai"], "zai"),
        (&["moonshot", "moonshot.ai"], "moonshotai"),
        (&["perplexity", "perplexity.ai"], "perplexity"),
    ];
    for (d, p) in table {
        if m(d) {
            return Some(p);
        }
    }
    if m(&["alibaba", "aliyuncs.com"]) || host_has_label_prefix(h, &["dashscope"]) {
        return Some("alibaba");
    }
    let table2: &[(&[&str], &'static str)] = &[
        (&["cerebras", "cerebras.ai"], "cerebras"),
        (&["replicate", "replicate.com"], "replicate"),
        (&["prodia", "prodia.com"], "prodia"),
        (&["luma", "lumalabs.ai"], "luma"),
    ];
    for (d, p) in table2 {
        if m(d) {
            return Some(p);
        }
    }
    if m(&["bytedance", "volces.com"]) || host_has_label(h, &["bytedance"]) {
        return Some("bytedance");
    }
    let table3: &[(&[&str], &'static str)] = &[
        (&["kling", "klingai.com"], "kling"),
        (&["elevenlabs", "elevenlabs.io"], "elevenlabs"),
        (&["assemblyai", "assemblyai.com"], "assemblyai"),
        (&["deepgram", "deepgram.com"], "deepgram"),
        (&["gladia", "gladia.io"], "gladia"),
        (&["lmnt", "lmnt.com"], "lmnt"),
        (&["hume", "hume.ai"], "hume"),
        (&["revai", "rev.ai"], "revai"),
        (&["baseten", "baseten.co"], "baseten"),
        (&["huggingface", "huggingface.co"], "huggingface"),
        (&["azure", "azure.com"], "azure"),
        (&["openai", "openai.com"], "openai"),
        (&["anthropic", "anthropic.com", "claude.ai"], "anthropic"),
        (&["google", "googleapis.com"], "google"),
        (&["mistral", "mistral.ai"], "mistral"),
        (&["cohere", "cohere.com"], "cohere"),
    ];
    for (d, p) in table3 {
        if m(d) {
            return Some(p);
        }
    }
    None
}

fn is_digit_run_prefix(s: &str, start: usize) -> usize {
    s.as_bytes()[start..].iter().take_while(|b| b.is_ascii_digit()).count()
}

/// OpenAI-style reasoning models (o-series, gpt-5 through gpt-9).
pub fn is_reasoning_model(model: &str) -> bool {
    let name = model_leaf_name(model);
    if name.starts_with('o') {
        let n = is_digit_run_prefix(&name, 1);
        if n > 0 && model_matches_family(&name, &name[..1 + n]) {
            return true;
        }
    }
    if let Some(rest) = name.strip_prefix("gpt-") {
        if rest.as_bytes().first().is_some_and(|b| (b'5'..=b'9').contains(b))
            && model_matches_family(&name, &name[..5])
        {
            return true;
        }
    }
    false
}

/// Providers that can route to OpenAI models.
pub fn can_host_openai_models(provider: &str) -> bool {
    matches!(provider, "openai" | "azure" | "openrouter" | "vercel")
}

pub fn is_gateway_provider(provider: &str) -> bool {
    matches!(provider, "openrouter" | "vercel")
}

/// Underlying provider from a gateway model prefix (`anthropic/claude-...` -> `anthropic`).
pub fn detect_gateway_sub_provider(model: &str) -> Option<&'static str> {
    let slash = model.find('/')?;
    if slash < 1 {
        return None;
    }
    let prefix = model[..slash].trim().to_lowercase();
    let name = match prefix.as_str() {
        "openai" => "openai",
        "anthropic" => "anthropic",
        "google" | "vertex" | "google-vertex" => "google",
        "mistral" | "mistralai" => "mistral",
        "deepseek" => "deepseek",
        "zai" | "z-ai" => "zai",
        "moonshotai" => "moonshotai",
        "cohere" => "cohere",
        "xai" | "x-ai" => "xai",
        _ => return None,
    };
    data().provider_name(name)
}

/// Bedrock vendor family of a model id (handles cross-region prefixes).
pub fn detect_bedrock_model_family(model: &str) -> Option<&'static str> {
    let leaf = model_leaf_name(model);
    let parts: Vec<&str> = leaf.split('.').collect();
    ["anthropic", "meta", "amazon", "mistral", "cohere", "ai21"]
        .into_iter()
        .find(|f| parts.contains(f))
}

pub(crate) fn is_bedrock_ergo_model(model: &str) -> bool {
    matches!(
        model_leaf_name(model).as_str(),
        "amazon.ergo-1.0" | "us.amazon.ergo-1.0" | "global.amazon.ergo-1.0"
    )
}

/// Whether a Bedrock model supports explicit prompt caching.
pub fn bedrock_supports_caching(model: &str) -> bool {
    match detect_bedrock_model_family(model) {
        Some("anthropic") => true,
        Some("amazon") => {
            let leaf = model_leaf_name(model);
            let parts: Vec<&str> = leaf.split('.').collect();
            let Some(i) = parts.iter().position(|p| *p == "amazon") else {
                return false;
            };
            if is_bedrock_ergo_model(model) {
                return true;
            }
            parts.get(i + 1).is_some_and(|name| {
                model_matches_family(name, "nova")
                    && !model_matches_family(name, "nova-2-sonic")
                    && !model_matches_family(name, "nova-2-5-sonic")
            })
        }
        _ => false,
    }
}

/// `~?typesafe/jev-(<version>[-YYYYMMDD]|latest)`
pub(crate) fn is_jev_model(model: &str) -> bool {
    let m = model.strip_prefix('~').unwrap_or(model);
    let Some(v) = m.strip_prefix("typesafe/jev-") else { return false };
    if v == "latest" {
        return true;
    }
    let (ver, date) = match v.find('-') {
        Some(i) => (&v[..i], Some(&v[i + 1..])),
        None => (v, None),
    };
    if let Some(d) = date {
        if !(d.len() == 8 && d.bytes().all(|b| b.is_ascii_digit())) {
            return false;
        }
    }
    !ver.is_empty()
        && ver
            .split('.')
            .all(|p| !p.is_empty() && p.bytes().all(|b| b.is_ascii_digit()))
}
