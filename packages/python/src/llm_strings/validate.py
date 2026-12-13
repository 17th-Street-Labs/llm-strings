"""Validate connection strings against provider specs."""
from __future__ import annotations

from dataclasses import dataclass
from typing import Any, Dict, List, Optional, Set

from ._js import fmt_num, js_number, js_trim, json_parse
from .normalize import normalize
from .parse import parse
from .providers import (
    PARAM_SPECS,
    PROVIDER_PARAMS,
    bedrock_supports_caching,
    is_bedrock_ergo_model,
    detect_bedrock_model_family,
    is_jev_model,
    model_matches_family,
)


@dataclass
class ValidationIssue:
    param: str
    value: str
    message: str
    severity: str  # "error" | "warning"


def _reverse_map(provider: str) -> Dict[str, str]:
    return {specific: canonical for canonical, specific in PROVIDER_PARAMS[provider].items()}


def _known_sub_params(gateway: str, sub: str) -> Set[str]:
    sub_canon = set(PROVIDER_PARAMS[sub].keys())
    return {g for c, g in PROVIDER_PARAMS[gateway].items() if c in sub_canon}


def _try_json(value: str) -> Any:
    """JSON.parse returning (ok, value)."""
    try:
        return True, json_parse(value)
    except Exception:
        return False, None


def _is_obj(x: Any) -> bool:
    return isinstance(x, dict)


def _fam(model: str, *families: str) -> bool:
    return any(model_matches_family(model, f) for f in families)


def validate(connection_string: str, strict: bool = False) -> List[ValidationIssue]:
    parsed = parse(connection_string)
    result = normalize(parsed)
    config, provider, sub_provider = result.config, result.provider, result.sub_provider
    model = config.model
    params = config.params
    issues: List[ValidationIssue] = []

    def add(param: str, value: str, message: str, severity: str = "error") -> None:
        issues.append(ValidationIssue(param, value, message, severity))

    if not provider:
        add(
            "host",
            config.host,
            'Unknown provider for host "%s". Validation skipped.' % config.host,
            "error" if strict else "warning",
        )
        return issues

    effective = sub_provider or provider
    specs = PARAM_SPECS[effective]
    if provider == "openrouter" and is_jev_model(model):
        for key, value in params.items():
            if key in (
                "temperature",
                "top_p",
                "max_tokens",
                "max_completion_tokens",
                "reasoning_effort",
                "stream",
            ):
                add(
                    key,
                    value,
                    'Jev uses the Decisions API and does not support chat generation parameter "%s".'
                    % key,
                )

    gateway_reverse = _reverse_map(provider) if sub_provider else None
    known = (
        _known_sub_params(provider, sub_provider)
        if sub_provider
        else set(PROVIDER_PARAMS[provider].values())
    )

    leaf = model.split("/")[-1].split(":")[0]
    is_astra63 = effective == "openai" and model_matches_family(leaf, "gpt-6.3-astra")
    is_minimax_adaptive = provider == "minimax" and _fam(model, "minimax-m4", "minimax-m3.1-flash")
    is_glm53 = effective == "zai" and leaf == "glm-5.3"
    is_kimi_k3 = effective == "moonshotai" and model_matches_family(model, "kimi-k3")

    def effort_value() -> Optional[str]:
        if "effort" in params:
            return params["effort"]
        return params.get("reasoning_effort")

    is_gemini4 = effective in ("google", "google-vertex") and _fam(
        model, "gemini-4-argon", "gemini-4-carbon", "gemini-4-neon", "gemini-4-hydrogen"
    )
    gemini_xhigh = _fam(model, "gemini-4-neon", "gemini-4-hydrogen")
    is_claude52 = effective == "anthropic" and _fam(
        model, "claude-fable-5-2", "claude-fable-5.2", "claude-mythos-5-2", "claude-mythos-5.2"
    )

    for key, value in params.items():
        if provider == "meta" and key == "reasoning_effort":
            full_effort = model in ("muse-wonder-1.0", "muse-ember-1.0", "muse-ember-1.1", "muse-spark-1.3")
            limited_effort = model in (
                "muse-spark-1.1", "muse-spark-1.2",
                "muse-spark-1.2-contributor", "muse-spark-1.3-contributor",
            )
            if (full_effort and value == "none") or (limited_effort and value in ("none", "max")):
                add(key, value, f'Reasoning effort "{value}" is not supported by {model}.', "error")
                continue

        if (
            provider == "cloudflare" and key == "reasoning_effort" and value == "auto"
            and model in ("@cf/deepseek-ai/deepseek-v4.1-flash-1017", "@cf/thinkingmachines/inkling-2-small")
        ):
            continue

        sub_spec: Optional[Dict[str, Any]] = None
        if sub_provider and gateway_reverse is not None:
            canonical = gateway_reverse.get(key, key)
            sub_key = PROVIDER_PARAMS[sub_provider].get(canonical)
            sub_spec = PARAM_SPECS[sub_provider].get(sub_key) if sub_key else None
        gateway_own_spec = (
            PARAM_SPECS[provider].get(key) if sub_provider and not sub_spec else None
        )

        if (
            effective == "openai"
            and (is_astra63 or _fam(model, "gpt-6-astra", "gpt-6.1-sol", "gpt-6.2-astra", "gpt-6.2-sol"))
            and key == "reasoning_effort"
            and value not in ("low", "medium", "high", "xhigh", "max")
        ):
            add(
                key,
                value,
                '"%s" must be one of [low, medium, high, xhigh, max] for %s, got "%s".'
                % (key, model, value),
            )
            continue

        if is_astra63 and provider == "openai" and key == "service_tier" and value == "fast":
            continue

        if is_astra63 and (
            (key in ("max_tokens", "max_completion_tokens", "max_output_tokens") and js_number(value) > 128_000)
            or (provider == "openai" and key == "service_tier" and value == "ultrafast")
        ):
            add(key, value, f'Unsupported "{key}" for GPT-6.3 Astra.')
            continue

        if is_minimax_adaptive:
            invalid = (
                (key == "reasoning_effort" and value in ("none", "minimal"))
                or (key == "reasoning_split" and value in ("false", "0"))
            )
            if key == "thinking":
                _, setting = _try_json(value)
                invalid = not isinstance(setting, dict) or setting.get("type") != "adaptive"
            if invalid:
                add(key, value, f'Unsupported "{key}" for this MiniMax model.')
                continue

        if effective == "openai" and model_matches_family(model, "gpt-6.1-terra") and key == "reasoning_effort" and value == "minimal":
            add(key, value, 'GPT-6.1 Terra does not support "minimal" reasoning effort.')
            continue

        if is_gemini4:
            if key in ("thinkingLevel", "reasoning_effort", "thinking_level", "effort"):
                if value not in ("low", "medium", "high") and not (gemini_xhigh and value == "xhigh"):
                    levels = "low, medium, high, or xhigh" if gemini_xhigh else "low, medium, or high"
                    add(key, value, f"Gemini 4 thinking level must be {levels} for this model.")
                continue
            if (
                key in ("thinkingBudget", "thinking_budget")
                or (key in ("maxOutputTokens", "max_tokens", "max_completion_tokens") and js_number(value) > 1048576)
                or (gemini_xhigh and (
                    key in ("frequencyPenalty", "frequency_penalty", "presencePenalty", "presence_penalty")
                    or (key in ("candidateCount", "n") and js_number(value) > 1)
                ))
            ):
                add(key, value, f'Unsupported "{key}" for this Gemini 4 model.')
                continue

        if is_claude52:
            kind = None
            if key in ("thinking", "tool_choice"):
                _, setting = _try_json(value)
                kind = setting.get("type") if _is_obj(setting) else None
            if (
                (key == "thinking" and kind != "adaptive")
                or (key == "tool_choice" and kind not in ("auto", "none"))
                or (key == "temperature" and js_number(value) != 1)
                or (key == "top_p" and js_number(value) != 0.99)
                or key == "top_k"
                or (key in ("max_tokens", "max_completion_tokens") and js_number(value) > 128000)
            ):
                add(key, value, f'Unsupported "{key}" for Claude Fable or Mythos 5.2.')
                continue

        if provider == "alibaba" and model_matches_family(model, "qwen4-max") and key == "thinking_budget":
            budget = float(js_number(value))
            if "reasoning_effort" in params or not budget.is_integer() or budget > 262144:
                add(key, value, "Qwen4 Max thinking budget must be an integer from 1 to 262144 and cannot be combined with reasoning effort.")
                continue

        if is_glm53 or is_kimi_k3:
            invalid = False
            if key == "thinking":
                ok, setting = _try_json(value)
                invalid = (not ok) or not (_is_obj(setting) and setting.get("type") == "enabled")
            if invalid or (key == "reasoning_effort" and value not in ("low", "high", "max")):
                add(
                    key,
                    value,
                    "%s always thinks; use enabled thinking and low, high, or max effort."
                    % ("GLM-5.3" if is_glm53 else "Kimi K3"),
                )
                continue

        if is_kimi_k3:
            fixed = {
                "temperature": 1,
                "top_p": 0.95,
                "n": 1,
                "presence_penalty": 0,
                "frequency_penalty": 0,
            }
            if (key in fixed and js_number(value) != fixed[key]) or (
                key == "max_completion_tokens" and js_number(value) > 1048576
            ):
                add(
                    key,
                    value,
                    'Unsupported "%s" for Kimi K3; use low/high/max effort, fixed sampling defaults, and at most 1048576 completion tokens.'
                    % key,
                )
                continue

        if effective == "anthropic" and _fam(model, "claude-haiku-5-5", "claude-haiku-5.5"):
            invalid = False
            if key == "thinking":
                ok, s = _try_json(value)
                if not ok or not _is_obj(s):
                    invalid = True
                else:
                    invalid = (
                        s.get("type") not in ("adaptive", "disabled")
                        or "budget_tokens" in s
                        or "budgetTokens" in s
                        or (s.get("type") == "disabled" and effort_value() in ("xhigh", "max"))
                    )
            if (
                invalid
                or (key == "temperature" and js_number(value) != 1)
                or (key == "top_p" and js_number(value) != 0.99)
                or key == "top_k"
            ):
                add(
                    key,
                    value,
                    "Claude Haiku 5.5 accepts adaptive thinking, or disabled thinking up to high effort; omit sampling parameters (only temperature=1 or top_p=0.99 are accepted).",
                )
                continue

        if (
            effective == "google"
            and model_matches_family(model, "gemini-3.8-flash")
            and key in ("thinkingLevel", "reasoning_effort")
            and value == "minimal"
        ):
            add(
                key,
                value,
                '"%s" does not support "minimal" for Gemini 3.8 Flash; use low, medium, or high.'
                % key,
            )
            continue

        if effective == "xai" and model_matches_family(model, "grok-4.7"):
            if key == "reasoning_effort" and value not in ("low", "medium", "high", "xhigh"):
                add(key, value, "Grok 4.7 reasoning effort must be low, medium, high, or xhigh.")
                continue
            if key in ("logprobs", "top_logprobs"):
                add(
                    key,
                    value,
                    'Grok 4.7 ignores "%s".' % key,
                    "error" if strict else "warning",
                )
                continue

        if (
            effective == "anthropic"
            and _fam(model, "claude-fable-5-1", "claude-opus-5-5")
            and key == "thinking"
        ):
            ok, thinking = _try_json(value)
            if not (ok and _is_obj(thinking) and "type" in thinking and thinking["type"] == "adaptive"):
                add(
                    key,
                    value,
                    'This Claude model requires adaptive thinking; use thinking={"type":"adaptive"} or omit it.',
                )
                continue

        if effective == "anthropic" and _fam(model, "claude-sonnet-5-5", "claude-sonnet-5.5"):
            if key in ("thinking", "tool_choice"):
                ok, setting = _try_json(value)
                typ = setting.get("type") if ok and _is_obj(setting) and "type" in setting else None
                bad = False
                if key == "thinking":
                    bad = (typ != "adaptive" and typ != "between_tools") or (
                        typ == "between_tools"
                        and (len(setting) != 1 or effort_value() in ("xhigh", "max"))
                    )
                else:
                    bad = typ != "auto" and typ != "none"
                if bad:
                    add(
                        key,
                        value,
                        "Claude Sonnet 5.5 accepts adaptive thinking, or between_tools at low, medium, or high effort."
                        if key == "thinking"
                        else 'Claude Sonnet 5.5 accepts tool_choice types "auto" and "none".',
                    )
                    continue
            if (
                (key == "temperature" and value != "1")
                or (key == "top_p" and value != "1")
                or key == "top_k"
            ):
                add(key, value, 'Claude Sonnet 5.5 does not accept a non-default "%s".' % key)
                continue

        if provider == "bedrock":
            family = detect_bedrock_model_family(model)
            if key == "topK" and family and family not in ("anthropic", "cohere", "mistral"):
                add(key, value, '"topK" is not supported by %s models on Bedrock.' % family)
                continue
            if key == "cache_ttl" and is_bedrock_ergo_model(model):
                add(key, value, "Use cache=true for Amazon Ergo. Bedrock sets the cache TTL.")
                continue
            if key == "cache_control" and not bedrock_supports_caching(model):
                add(
                    key,
                    value,
                    "Explicit prompt caching is not supported for Bedrock %s models."
                    % (family or "unknown"),
                )
                continue

        if key not in known and not specs.get(key) and not gateway_own_spec:
            if strict:
                add(key, value, 'Unknown param "%s" for %s.' % (key, effective))
            continue

        spec = sub_spec or gateway_own_spec or specs.get(key)
        if not spec:
            continue

        if effective == "anthropic" or (
            provider == "bedrock" and detect_bedrock_model_family(model) == "anthropic"
        ):
            if key in ("temperature", "top_p", "topP"):
                other = ("topP" if provider == "bedrock" else "top_p") if key == "temperature" else "temperature"
                if key == "temperature" and other in params:
                    add(
                        key,
                        value,
                        'Cannot specify both "temperature" and "%s" for Anthropic models.' % other,
                    )

        stype = spec.get("type")
        if stype == "number":
            num = js_number(value)
            if num != num:
                add(key, value, '"%s" should be a number, got "%s".' % (key, value))
                continue
            if spec.get("min") is not None and num < spec["min"]:
                add(key, value, '"%s" must be >= %s, got %s.' % (key, fmt_num(spec["min"]), fmt_num(num)))
            if spec.get("max") is not None and num > spec["max"]:
                add(key, value, '"%s" must be <= %s, got %s.' % (key, fmt_num(spec["max"]), fmt_num(num)))

        if stype == "boolean":
            if value not in ("true", "false", "0", "1"):
                add(key, value, '"%s" should be a boolean (true/false), got "%s".' % (key, value))

        if stype in ("json", "string[]"):
            good = True
            if stype == "string[]" and not js_trim(value).startswith("["):
                pass  # comma-separated list is always acceptable
            else:
                ok, parsed_json = _try_json(value)
                good = ok
                if good and stype == "string[]":
                    good = isinstance(parsed_json, list) and all(
                        isinstance(i, str) for i in parsed_json
                    )
            if not good:
                add(
                    key,
                    value,
                    '"%s" should be a JSON array of strings.' % key
                    if stype == "string[]"
                    else '"%s" should be valid JSON.' % key,
                )

        if stype == "string" and spec.get("values"):
            if value not in spec["values"]:
                add(
                    key,
                    value,
                    '"%s" must be one of [%s], got "%s".' % (key, ", ".join(spec["values"]), value),
                )

    return issues
