use crate::jsnum::{fmt_number, js_trim, to_number};
use crate::normalize::{normalize, NormalizeOptions};
use crate::parse::{parse, Error};
use crate::providers::*;
use serde::Serialize;
use serde_json::Value;
use std::collections::{HashMap, HashSet};

#[derive(Debug, Clone, Copy, PartialEq, Eq, Serialize)]
#[serde(rename_all = "lowercase")]
pub enum Severity {
    Error,
    Warning,
}

#[derive(Debug, Clone, PartialEq, Eq, Serialize)]
pub struct ValidationIssue {
    pub param: String,
    pub value: String,
    pub message: String,
    pub severity: Severity,
}

#[derive(Debug, Clone, Copy, Default)]
pub struct ValidateOptions {
    /// Report unknown providers/params as errors and promote warnings to errors.
    pub strict: bool,
}

fn json(value: &str) -> Option<Value> {
    serde_json::from_str(value).ok()
}

fn in_list(v: Option<&str>, list: &[&str]) -> bool {
    v.is_some_and(|v| list.contains(&v))
}

fn num_ne(value: &str, n: f64) -> bool {
    to_number(value) != n
}

/// Validate a connection string. Parses and normalizes it, then checks params
/// against provider specs and model-specific rules.
pub fn validate(
    connection_string: &str,
    options: &ValidateOptions,
) -> Result<Vec<ValidationIssue>, Error> {
    let d = data();
    let parsed = parse(connection_string)?;
    let res = normalize(&parsed, &NormalizeOptions::default());
    let (config, provider, sub_provider) = (res.config, res.provider, res.sub_provider);
    let mut issues: Vec<ValidationIssue> = Vec::new();
    let strict = options.strict;
    let mut add = |param: &str, value: &str, message: String, sev: Severity| {
        issues.push(ValidationIssue {
            param: param.to_string(),
            value: value.to_string(),
            message,
            severity: sev,
        });
    };

    let Some(provider) = provider else {
        add(
            "host",
            &config.host,
            format!(
                "Unknown provider for host \"{}\". Validation skipped.",
                config.host
            ),
            if strict {
                Severity::Error
            } else {
                Severity::Warning
            },
        );
        return Ok(issues);
    };

    let model = config.model.as_str();
    let effective = sub_provider.unwrap_or(provider);
    let empty_specs = HashMap::new();
    let specs = d.def(effective).map(|x| &x.specs).unwrap_or(&empty_specs);
    let gateway_def = d.def(provider).unwrap();

    if provider == "openrouter" && is_jev_model(model) {
        for (key, value) in config.params.iter() {
            if [
                "temperature",
                "top_p",
                "max_tokens",
                "max_completion_tokens",
                "reasoning_effort",
                "stream",
            ]
            .contains(&key)
            {
                add(
                    key,
                    value,
                    format!("Jev uses the Decisions API and does not support chat generation parameter \"{key}\"."),
                    Severity::Error,
                );
            }
        }
    }

    // gateway param -> canonical (later entries override earlier ones)
    let gateway_reverse: Option<HashMap<&str, &str>> = sub_provider.map(|_| {
        let mut m = HashMap::new();
        for (c, s) in &gateway_def.params {
            m.insert(s.as_str(), c.as_str());
        }
        m
    });

    let known_params: HashSet<&str> = match sub_provider {
        Some(sp) => {
            let sub = d.def(sp).unwrap();
            gateway_def
                .params
                .iter()
                .filter(|(c, _)| sub.params.iter().any(|(sc, _)| sc == c))
                .map(|(_, g)| g.as_str())
                .collect()
        }
        None => gateway_def.params.iter().map(|(_, v)| v.as_str()).collect(),
    };

    let leaf = model.rsplit('/').next().and_then(|s| s.split(':').next()).unwrap_or("");
    let is_astra63 = effective == "openai" && model_matches_family(leaf, "gpt-6.3-astra");
    let is_minimax_adaptive = provider == "minimax" && ["minimax-m4", "minimax-m3.1-flash"]
        .iter().any(|family| model_matches_family(model, family));
    let is_glm53 = effective == "zai" && leaf == "glm-5.3";
    let is_kimi_k3 = effective == "moonshotai" && model_matches_family(model, "kimi-k3");
    let effort_val = config
        .params
        .get("effort")
        .or_else(|| config.params.get("reasoning_effort"));
    let high_effort = in_list(effort_val, &["xhigh", "max"]);

    let is_gemini4 = ["google", "google-vertex"].contains(&effective)
        && [
            "gemini-4-argon",
            "gemini-4-carbon",
            "gemini-4-neon",
            "gemini-4-hydrogen",
        ]
        .iter()
        .any(|family| model_matches_family(model, family));
    let gemini_xhigh = ["gemini-4-neon", "gemini-4-hydrogen"]
        .iter()
        .any(|family| model_matches_family(model, family));
    let is_claude52 = effective == "anthropic"
        && [
            "claude-fable-5-2",
            "claude-fable-5.2",
            "claude-mythos-5-2",
            "claude-mythos-5.2",
        ]
        .iter()
        .any(|family| model_matches_family(model, family));

    for (key, value) in config.params.iter() {
        if provider == "meta" && key == "reasoning_effort" {
            let full_effort = matches!(
                model,
                "muse-wonder-1.0" | "muse-ember-1.0" | "muse-ember-1.1" | "muse-spark-1.3"
            );
            let limited_effort = matches!(
                model,
                "muse-spark-1.1"
                    | "muse-spark-1.2"
                    | "muse-spark-1.2-contributor"
                    | "muse-spark-1.3-contributor"
            );
            if (full_effort && value == "none")
                || (limited_effort && matches!(value, "none" | "max"))
            {
                add(
                    key,
                    value,
                    format!("Reasoning effort \"{value}\" is not supported by {model}."),
                    Severity::Error,
                );
                continue;
            }
        }

        if provider == "cloudflare"
            && key == "reasoning_effort"
            && value == "auto"
            && matches!(
                model,
                "@cf/deepseek-ai/deepseek-v4.1-flash-1017" | "@cf/thinkingmachines/inkling-2-small"
            )
        {
            continue;
        }

        let sub_spec = match (sub_provider, &gateway_reverse) {
            (Some(sp), Some(rev)) => {
                let canonical = rev.get(key).copied().unwrap_or(key);
                d.def(sp)
                    .and_then(|def| def.param(canonical))
                    .filter(|k| !k.is_empty())
                    .and_then(|k| d.def(sp).unwrap().specs.get(k))
            }
            _ => None,
        };
        let gateway_own_spec = if sub_provider.is_some() && sub_spec.is_none() {
            gateway_def.specs.get(key)
        } else {
            None
        };

        if effective == "openai"
            && (is_astra63 || ["gpt-6-astra", "gpt-6.1-sol", "gpt-6.2-astra", "gpt-6.2-sol"]
                .iter()
                .any(|f| model_matches_family(model, f)))
            && key == "reasoning_effort"
            && !["low", "medium", "high", "xhigh", "max"].contains(&value)
        {
            add(key, value, format!("\"{key}\" must be one of [low, medium, high, xhigh, max] for {model}, got \"{value}\"."), Severity::Error);
            continue;
        }

        if is_astra63 && provider == "openai" && key == "service_tier" && value == "fast" {
            continue;
        }

        if is_astra63
            && ((matches!(key, "max_tokens" | "max_completion_tokens" | "max_output_tokens") && to_number(value) > 128_000.0)
                || (provider == "openai" && key == "service_tier" && value == "ultrafast"))
        {
            add(key, value, format!("Unsupported \"{key}\" for GPT-6.3 Astra."), Severity::Error);
            continue;
        }

        if is_minimax_adaptive
            && ((key == "reasoning_effort" && matches!(value, "none" | "minimal"))
                || (key == "reasoning_split" && matches!(value, "false" | "0"))
                || (key == "thinking" && json(value).and_then(|s| s.get("type").cloned()) != Some(Value::from("adaptive"))))
        {
            add(key, value, format!("Unsupported \"{key}\" for this MiniMax model."), Severity::Error);
            continue;
        }

        if effective == "openai"
            && model_matches_family(model, "gpt-6.1-terra")
            && key == "reasoning_effort"
            && value == "minimal"
        {
            add(
                key,
                value,
                "GPT-6.1 Terra does not support \"minimal\" reasoning effort.".into(),
                Severity::Error,
            );
            continue;
        }

        if is_gemini4 {
            if matches!(
                key,
                "thinkingLevel" | "reasoning_effort" | "thinking_level" | "effort"
            ) {
                if !["low", "medium", "high"].contains(&value)
                    && !(gemini_xhigh && value == "xhigh")
                {
                    let levels = if gemini_xhigh {
                        "low, medium, high, or xhigh"
                    } else {
                        "low, medium, or high"
                    };
                    add(
                        key,
                        value,
                        format!("Gemini 4 thinking level must be {levels} for this model."),
                        Severity::Error,
                    );
                }
                continue;
            }
            if matches!(key, "thinkingBudget" | "thinking_budget")
                || (matches!(
                    key,
                    "maxOutputTokens" | "max_tokens" | "max_completion_tokens"
                ) && to_number(value) > 1048576.0)
                || (gemini_xhigh
                    && (matches!(
                        key,
                        "frequencyPenalty"
                            | "frequency_penalty"
                            | "presencePenalty"
                            | "presence_penalty"
                    ) || (matches!(key, "candidateCount" | "n") && to_number(value) > 1.0)))
            {
                add(
                    key,
                    value,
                    format!("Unsupported \"{key}\" for this Gemini 4 model."),
                    Severity::Error,
                );
                continue;
            }
        }

        if is_claude52 {
            let setting = if matches!(key, "thinking" | "tool_choice") {
                json(value)
            } else {
                None
            };
            let kind = setting
                .as_ref()
                .and_then(|obj| obj.get("type"))
                .and_then(Value::as_str);
            if (key == "thinking" && kind != Some("adaptive"))
                || (key == "tool_choice" && !matches!(kind, Some("auto" | "none")))
                || (key == "temperature" && num_ne(value, 1.0))
                || (key == "top_p" && num_ne(value, 0.99))
                || key == "top_k"
                || (matches!(key, "max_tokens" | "max_completion_tokens")
                    && to_number(value) > 128000.0)
            {
                add(
                    key,
                    value,
                    format!("Unsupported \"{key}\" for Claude Fable or Mythos 5.2."),
                    Severity::Error,
                );
                continue;
            }
        }

        if provider == "alibaba"
            && model_matches_family(model, "qwen4-max")
            && key == "thinking_budget"
        {
            let budget = to_number(value);
            if config.params.get("reasoning_effort").is_some()
                || budget.fract() != 0.0
                || budget > 262144.0
            {
                add(key, value, "Qwen4 Max thinking budget must be an integer from 1 to 262144 and cannot be combined with reasoning effort.".into(), Severity::Error);
                continue;
            }
        }

        if is_glm53 || is_kimi_k3 {
            let mut invalid = false;
            if key == "thinking" {
                invalid = match json(value) {
                    Some(Value::Object(o)) => {
                        o.get("type").and_then(Value::as_str) != Some("enabled")
                    }
                    _ => true,
                };
            }
            if invalid || (key == "reasoning_effort" && !["low", "high", "max"].contains(&value)) {
                add(
                    key,
                    value,
                    format!(
                        "{} always thinks; use enabled thinking and low, high, or max effort.",
                        if is_glm53 { "GLM-5.3" } else { "Kimi K3" }
                    ),
                    Severity::Error,
                );
                continue;
            }
        }

        if is_kimi_k3 {
            let fixed = match key {
                "temperature" => Some(1.0),
                "top_p" => Some(0.95),
                "n" => Some(1.0),
                "presence_penalty" | "frequency_penalty" => Some(0.0),
                _ => None,
            };
            if fixed.is_some_and(|f| num_ne(value, f))
                || (key == "max_completion_tokens" && to_number(value) > 1048576.0)
            {
                add(key, value, format!("Unsupported \"{key}\" for Kimi K3; use low/high/max effort, fixed sampling defaults, and at most 1048576 completion tokens."), Severity::Error);
                continue;
            }
        }

        if effective == "anthropic"
            && ["claude-haiku-5-5", "claude-haiku-5.5"]
                .iter()
                .any(|f| model_matches_family(model, f))
        {
            let mut invalid = false;
            if key == "thinking" {
                invalid = match json(value) {
                    Some(Value::Object(o)) => {
                        let ty = o.get("type").and_then(Value::as_str);
                        (ty != Some("adaptive") && ty != Some("disabled"))
                            || o.contains_key("budget_tokens")
                            || o.contains_key("budgetTokens")
                            || (ty == Some("disabled") && high_effort)
                    }
                    _ => true,
                };
            }
            if invalid
                || (key == "temperature" && num_ne(value, 1.0))
                || (key == "top_p" && num_ne(value, 0.99))
                || key == "top_k"
            {
                add(key, value, "Claude Haiku 5.5 accepts adaptive thinking, or disabled thinking up to high effort; omit sampling parameters (only temperature=1 or top_p=0.99 are accepted).".into(), Severity::Error);
                continue;
            }
        }

        if effective == "google"
            && model_matches_family(model, "gemini-3.8-flash")
            && (key == "thinkingLevel" || key == "reasoning_effort")
            && value == "minimal"
        {
            add(key, value, format!("\"{key}\" does not support \"minimal\" for Gemini 3.8 Flash; use low, medium, or high."), Severity::Error);
            continue;
        }

        if effective == "xai" && model_matches_family(model, "grok-4.7") {
            if key == "reasoning_effort" && !["low", "medium", "high", "xhigh"].contains(&value) {
                add(
                    key,
                    value,
                    "Grok 4.7 reasoning effort must be low, medium, high, or xhigh.".into(),
                    Severity::Error,
                );
                continue;
            }
            if key == "logprobs" || key == "top_logprobs" {
                add(
                    key,
                    value,
                    format!("Grok 4.7 ignores \"{key}\"."),
                    if strict {
                        Severity::Error
                    } else {
                        Severity::Warning
                    },
                );
                continue;
            }
        }

        if effective == "anthropic"
            && ["claude-fable-5-1", "claude-opus-5-5"]
                .iter()
                .any(|f| model_matches_family(model, f))
            && key == "thinking"
        {
            let ok = matches!(json(value), Some(Value::Object(o)) if o.get("type").and_then(Value::as_str) == Some("adaptive"));
            if !ok {
                add(key, value, "This Claude model requires adaptive thinking; use thinking={\"type\":\"adaptive\"} or omit it.".into(), Severity::Error);
                continue;
            }
        }

        if effective == "anthropic"
            && ["claude-sonnet-5-5", "claude-sonnet-5.5"]
                .iter()
                .any(|f| model_matches_family(model, f))
        {
            if key == "thinking" || key == "tool_choice" {
                let setting = json(value);
                let obj = setting.as_ref().and_then(Value::as_object);
                let ty = obj.and_then(|o| o.get("type")).and_then(Value::as_str);
                let bad = if key == "thinking" {
                    (ty != Some("adaptive") && ty != Some("between_tools"))
                        || (ty == Some("between_tools")
                            && (obj.map_or(0, |o| o.len()) != 1 || high_effort))
                } else {
                    ty != Some("auto") && ty != Some("none")
                };
                if bad {
                    add(
                        key,
                        value,
                        if key == "thinking" {
                            "Claude Sonnet 5.5 accepts adaptive thinking, or between_tools at low, medium, or high effort.".into()
                        } else {
                            "Claude Sonnet 5.5 accepts tool_choice types \"auto\" and \"none\"."
                                .into()
                        },
                        Severity::Error,
                    );
                    continue;
                }
            }
            if (key == "temperature" && value != "1")
                || (key == "top_p" && value != "1")
                || key == "top_k"
            {
                add(
                    key,
                    value,
                    format!("Claude Sonnet 5.5 does not accept a non-default \"{key}\"."),
                    Severity::Error,
                );
                continue;
            }
        }

        if provider == "bedrock" {
            let family = detect_bedrock_model_family(model);
            if key == "topK"
                && family.is_some_and(|f| f != "anthropic" && f != "cohere" && f != "mistral")
            {
                add(
                    key,
                    value,
                    format!(
                        "\"topK\" is not supported by {} models on Bedrock.",
                        family.unwrap()
                    ),
                    Severity::Error,
                );
                continue;
            }
            if key == "cache_ttl" && is_bedrock_ergo_model(model) {
                add(key, value, "Use cache=true for Amazon Ergo. Bedrock sets the cache TTL.".into(), Severity::Error);
                continue;
            }
            if key == "cache_control" && !bedrock_supports_caching(model) {
                add(
                    key,
                    value,
                    format!(
                        "Explicit prompt caching is not supported for Bedrock {} models.",
                        family.unwrap_or("unknown")
                    ),
                    Severity::Error,
                );
                continue;
            }
        }

        let spec_here = specs.get(key);
        if !known_params.contains(key) && spec_here.is_none() && gateway_own_spec.is_none() {
            if strict {
                add(
                    key,
                    value,
                    format!("Unknown param \"{key}\" for {effective}."),
                    Severity::Error,
                );
            }
            continue;
        }

        let Some(spec) = sub_spec.or(gateway_own_spec).or(spec_here) else {
            continue;
        };

        if (effective == "anthropic"
            || (provider == "bedrock" && detect_bedrock_model_family(model) == Some("anthropic")))
            && (key == "temperature" || key == "top_p" || key == "topP")
        {
            let other = if key == "temperature" {
                if provider == "bedrock" {
                    "topP"
                } else {
                    "top_p"
                }
            } else {
                "temperature"
            };
            if key == "temperature" && config.params.contains_key(other) {
                add(
                    key,
                    value,
                    format!(
                        "Cannot specify both \"temperature\" and \"{other}\" for Anthropic models."
                    ),
                    Severity::Error,
                );
            }
        }

        match spec.ty.as_str() {
            "number" => {
                let num = to_number(value);
                if num.is_nan() {
                    add(
                        key,
                        value,
                        format!("\"{key}\" should be a number, got \"{value}\"."),
                        Severity::Error,
                    );
                    continue;
                }
                if let Some(min) = spec.min {
                    if num < min {
                        add(
                            key,
                            value,
                            format!(
                                "\"{key}\" must be >= {}, got {}.",
                                fmt_number(min),
                                fmt_number(num)
                            ),
                            Severity::Error,
                        );
                    }
                }
                if let Some(max) = spec.max {
                    if num > max {
                        add(
                            key,
                            value,
                            format!(
                                "\"{key}\" must be <= {}, got {}.",
                                fmt_number(max),
                                fmt_number(num)
                            ),
                            Severity::Error,
                        );
                    }
                }
            }
            "boolean" => {
                if !["true", "false", "0", "1"].contains(&value) {
                    add(
                        key,
                        value,
                        format!("\"{key}\" should be a boolean (true/false), got \"{value}\"."),
                        Severity::Error,
                    );
                }
            }
            "json" => {
                if json(value).is_none() {
                    add(
                        key,
                        value,
                        format!("\"{key}\" should be valid JSON."),
                        Severity::Error,
                    );
                }
            }
            "string[]" => {
                let ok = if js_trim(value).starts_with('[') {
                    matches!(json(value), Some(Value::Array(a)) if a.iter().all(Value::is_string))
                } else {
                    true
                };
                if !ok {
                    add(
                        key,
                        value,
                        format!("\"{key}\" should be a JSON array of strings."),
                        Severity::Error,
                    );
                }
            }
            "string" => {
                if let Some(values) = &spec.values {
                    if !values.iter().any(|v| v == value) {
                        add(
                            key,
                            value,
                            format!(
                                "\"{key}\" must be one of [{}], got \"{value}\".",
                                values.join(", ")
                            ),
                            Severity::Error,
                        );
                    }
                }
            }
            _ => {}
        }
    }

    Ok(issues)
}
