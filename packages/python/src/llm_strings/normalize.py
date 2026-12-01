"""Normalize params for the target provider."""
from __future__ import annotations

import re
from dataclasses import dataclass, field, replace
from typing import Dict, List, Optional

from .parse import LlmConnectionConfig
from .providers import (
    ALIASES,
    CACHE_TTLS,
    CACHE_VALUES,
    PROVIDER_PARAMS,
    REASONING_MODEL_UNSUPPORTED,
    bedrock_supports_caching,
    can_host_openai_models,
    detect_gateway_sub_provider,
    detect_provider,
    is_gateway_provider,
    is_reasoning_model,
    model_matches_family,
    provider_from_host_alias,
)

_DURATION_RE = re.compile(r"^[0-9]+[mh]\Z")


@dataclass
class NormalizeChange:
    from_: str
    to: str
    value: str
    reason: str


@dataclass
class NormalizeResult:
    config: LlmConnectionConfig
    provider: Optional[str]
    sub_provider: Optional[str]
    changes: List[NormalizeChange] = field(default_factory=list)


def normalize(config: LlmConnectionConfig, verbose: bool = False) -> NormalizeResult:
    provider = (
        provider_from_host_alias(config.host_alias) if config.host_alias else None
    ) or detect_provider(config.host)
    sub_provider = (
        detect_gateway_sub_provider(config.model)
        if provider and is_gateway_provider(provider)
        else None
    )
    changes: List[NormalizeChange] = []
    params: Dict[str, str] = {}
    model = config.model

    effort = None
    for k, v in config.params.items():
        if ALIASES.get(k, k) == "effort":
            effort = v
    supports_no_reasoning = any(
        model_matches_family(model, f) for f in ("gpt-6-sol", "gpt-6-luna", "gpt-6.1-terra")
    )

    for raw_key, value in config.params.items():
        key = raw_key

        if key in ALIASES:
            canonical = ALIASES[key]
            if verbose:
                changes.append(
                    NormalizeChange(
                        key, canonical, value, 'alias: "%s" \u2192 "%s"' % (key, canonical)
                    )
                )
            key = canonical

        if key == "cache" and provider:
            cache_value = CACHE_VALUES.get(provider)
            if provider == "bedrock" and not bedrock_supports_caching(model):
                cache_value = None
            if not cache_value:
                if verbose:
                    changes.append(
                        NormalizeChange(
                            "cache",
                            "(dropped)",
                            value,
                            "%s does not use a cache param for this model (caching is automatic or unsupported)"
                            % provider,
                        )
                    )
                continue
            is_bool = value in ("true", "1", "yes")
            is_duration = bool(_DURATION_RE.match(value))
            if is_bool or is_duration:
                provider_key = PROVIDER_PARAMS.get(provider, {}).get("cache") or "cache"
                if verbose:
                    changes.append(
                        NormalizeChange(
                            "cache",
                            provider_key,
                            cache_value,
                            "cache=%s \u2192 %s=%s for %s"
                            % (value, provider_key, cache_value, provider),
                        )
                    )
                params[provider_key] = cache_value
                if is_duration and CACHE_TTLS.get(provider) is not None:
                    if verbose:
                        changes.append(
                            NormalizeChange(
                                "cache",
                                "cache_ttl",
                                value,
                                "cache=%s \u2192 cache_ttl=%s for %s"
                                % (value, value, provider),
                            )
                        )
                    params["cache_ttl"] = value
                continue

        if provider and provider in PROVIDER_PARAMS:
            provider_key = PROVIDER_PARAMS[provider].get(key)
            if provider_key and provider_key != key:
                if verbose:
                    changes.append(
                        NormalizeChange(
                            key,
                            provider_key,
                            value,
                            '%s uses "%s" instead of "%s"' % (provider, provider_key, key),
                        )
                    )
                key = provider_key

        if (
            provider == "moonshotai"
            and model_matches_family(model, "kimi-k3")
            and key == "max_tokens"
        ):
            if verbose:
                changes.append(
                    NormalizeChange(
                        key,
                        "max_completion_tokens",
                        value,
                        "Kimi K3 uses max_completion_tokens instead of max_tokens",
                    )
                )
            key = "max_completion_tokens"

        if (
            provider
            and can_host_openai_models(provider)
            and is_reasoning_model(model)
            and key == "max_tokens"
        ):
            if verbose:
                changes.append(
                    NormalizeChange(
                        "max_tokens",
                        "max_completion_tokens",
                        value,
                        "OpenAI reasoning models use max_completion_tokens instead of max_tokens",
                    )
                )
            key = "max_completion_tokens"

        is_gpt6_unsupported = any(
            model_matches_family(model, f)
            for f in ("gpt-6-astra", "gpt-6.1-sol", "gpt-6.2-astra", "gpt-6.2-sol", "gpt-6-sol", "gpt-6-luna", "gpt-6.1-terra")
        ) and key in ("top_logprobs", "logprobs")

        if (
            provider
            and can_host_openai_models(provider)
            and is_reasoning_model(model)
            and not (
                supports_no_reasoning
                and effort == "none"
                and key in ("temperature", "top_p", "top_logprobs", "logprobs")
            )
            and (key in REASONING_MODEL_UNSUPPORTED or is_gpt6_unsupported)
        ):
            if verbose:
                changes.append(
                    NormalizeChange(
                        key,
                        "(dropped)",
                        value,
                        '%s reasoning model "%s" does not support "%s"'
                        % (provider, model, key),
                    )
                )
            continue

        params[key] = value

    return NormalizeResult(replace(config, params=params), provider, sub_provider, changes)
