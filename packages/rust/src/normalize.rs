use crate::parse::{LlmConnectionConfig, Params};
use crate::providers::*;
use serde::Serialize;

/// One recorded transformation (only collected in verbose mode).
#[derive(Debug, Clone, PartialEq, Eq, Serialize)]
pub struct NormalizeChange {
    pub from: String,
    pub to: String,
    pub value: String,
    pub reason: String,
}

#[derive(Debug, Clone, PartialEq, Eq, Serialize)]
#[serde(rename_all = "camelCase")]
pub struct NormalizeResult {
    pub config: LlmConnectionConfig,
    pub provider: Option<&'static str>,
    /// Underlying provider extracted from a gateway model prefix.
    pub sub_provider: Option<&'static str>,
    pub changes: Vec<NormalizeChange>,
}

#[derive(Debug, Clone, Copy, Default)]
pub struct NormalizeOptions {
    /// Include a detailed change log in the result.
    pub verbose: bool,
}

fn is_duration(v: &str) -> bool {
    let b = v.as_bytes();
    b.len() >= 2
        && matches!(b[b.len() - 1], b'm' | b'h')
        && b[..b.len() - 1].iter().all(|c| c.is_ascii_digit())
}

/// Normalize a config's params for its target provider: expand aliases, map to
/// provider-specific names, rewrite `cache`, and apply reasoning-model rules.
pub fn normalize(config: &LlmConnectionConfig, options: &NormalizeOptions) -> NormalizeResult {
    let d = data();
    let verbose = options.verbose;
    let provider = config
        .host_alias
        .as_deref()
        .and_then(provider_from_host_alias)
        .or_else(|| detect_provider(&config.host));
    let sub_provider = match provider {
        Some(p) if is_gateway_provider(p) => detect_gateway_sub_provider(&config.model),
        _ => None,
    };
    let mut changes = Vec::new();
    let mut params = Params::new();
    let canon = |k: &str| d.param_aliases.get(k).cloned();
    // Last value wins, as with Object.fromEntries.
    let effort: Option<&str> = config
        .params
        .iter()
        .filter(|(k, _)| canon(k).as_deref().unwrap_or(k) == "effort")
        .last()
        .map(|(_, v)| v);
    let model = config.model.as_str();
    let supports_no_reasoning = ["gpt-6-sol", "gpt-6-luna", "gpt-6.1-terra"]
        .iter()
        .any(|f| model_matches_family(model, f));
    let provider_def = provider.and_then(|p| d.def(p));

    for (raw_key, value) in config.params.iter() {
        let mut key = raw_key.to_string();

        if let Some(c) = canon(&key) {
            if verbose {
                changes.push(NormalizeChange {
                    from: key.clone(),
                    to: c.clone(),
                    value: value.to_string(),
                    reason: format!("alias: \"{key}\" → \"{c}\""),
                });
            }
            key = c;
        }

        if key == "cache" {
            if let (Some(p), Some(def)) = (provider, provider_def) {
                let mut cache_value = def.cache_value.clone();
                if p == "bedrock" && !bedrock_supports_caching(model) {
                    cache_value = None;
                }
                let Some(cache_value) = cache_value else {
                    if verbose {
                        changes.push(NormalizeChange {
                            from: "cache".into(),
                            to: "(dropped)".into(),
                            value: value.to_string(),
                            reason: format!("{p} does not use a cache param for this model (caching is automatic or unsupported)"),
                        });
                    }
                    continue;
                };
                let is_bool = matches!(value, "true" | "1" | "yes");
                let dur = is_duration(value);
                if is_bool || dur {
                    let provider_key = def.param("cache").unwrap_or("cache").to_string();
                    if verbose {
                        changes.push(NormalizeChange {
                            from: "cache".into(),
                            to: provider_key.clone(),
                            value: cache_value.clone(),
                            reason: format!("cache={value} → {provider_key}={cache_value} for {p}"),
                        });
                    }
                    params.set(provider_key, cache_value);
                    if dur && def.cache_ttls.is_some() {
                        if verbose {
                            changes.push(NormalizeChange {
                                from: "cache".into(),
                                to: "cache_ttl".into(),
                                value: value.to_string(),
                                reason: format!("cache={value} → cache_ttl={value} for {p}"),
                            });
                        }
                        params.set("cache_ttl", value);
                    }
                    continue;
                }
            }
        }

        if let (Some(p), Some(def)) = (provider, provider_def) {
            if let Some(pk) = def.param(&key) {
                if !pk.is_empty() && pk != key {
                    if verbose {
                        changes.push(NormalizeChange {
                            from: key.clone(),
                            to: pk.to_string(),
                            value: value.to_string(),
                            reason: format!("{p} uses \"{pk}\" instead of \"{key}\""),
                        });
                    }
                    key = pk.to_string();
                }
            }
        }

        if provider == Some("moonshotai") && model_matches_family(model, "kimi-k3") && key == "max_tokens" {
            if verbose {
                changes.push(NormalizeChange {
                    from: key.clone(),
                    to: "max_completion_tokens".into(),
                    value: value.to_string(),
                    reason: "Kimi K3 uses max_completion_tokens instead of max_tokens".into(),
                });
            }
            key = "max_completion_tokens".into();
        }

        let openai_reasoning = provider.is_some_and(can_host_openai_models) && is_reasoning_model(model);

        if openai_reasoning && key == "max_tokens" {
            if verbose {
                changes.push(NormalizeChange {
                    from: "max_tokens".into(),
                    to: "max_completion_tokens".into(),
                    value: value.to_string(),
                    reason: "OpenAI reasoning models use max_completion_tokens instead of max_tokens".into(),
                });
            }
            key = "max_completion_tokens".into();
        }

        let is_gpt6_unsupported = ["gpt-6-astra", "gpt-6.1-sol", "gpt-6.2-astra", "gpt-6.2-sol", "gpt-6-sol", "gpt-6-luna", "gpt-6.1-terra"]
            .iter()
            .any(|f| model_matches_family(model, f))
            && (key == "top_logprobs" || key == "logprobs");

        if openai_reasoning
            && !(supports_no_reasoning
                && effort == Some("none")
                && ["temperature", "top_p", "top_logprobs", "logprobs"].contains(&key.as_str()))
            && (d.reasoning_unsupported.iter().any(|k| *k == key) || is_gpt6_unsupported)
        {
            if verbose {
                changes.push(NormalizeChange {
                    from: key.clone(),
                    to: "(dropped)".into(),
                    value: value.to_string(),
                    reason: format!(
                        "{} reasoning model \"{model}\" does not support \"{key}\"",
                        provider.unwrap()
                    ),
                });
            }
            continue;
        }

        params.set(key, value);
    }

    let mut out = config.clone();
    out.params = params;
    NormalizeResult { config: out, provider, sub_provider, changes }
}
