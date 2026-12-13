"""Provider knowledge: params, specs, host/model detection."""
from __future__ import annotations

import re
from typing import Any, Dict, List, Optional, Set

from ._data import DATA
from ._js import js_trim

PROVIDER_DEFINITIONS: Dict[str, Dict[str, Any]] = DATA["providerDefinitions"]
ALIASES: Dict[str, str] = DATA["paramAliases"]
PROVIDER_PARAMS: Dict[str, Dict[str, str]] = {
    p: d["params"] for p, d in PROVIDER_DEFINITIONS.items()
}
PARAM_SPECS: Dict[str, Dict[str, Dict[str, Any]]] = {
    p: d["specs"] for p, d in PROVIDER_DEFINITIONS.items()
}
CACHE_VALUES: Dict[str, str] = {
    p: d["cacheValue"] for p, d in PROVIDER_DEFINITIONS.items() if "cacheValue" in d
}
CACHE_TTLS: Dict[str, List[str]] = {
    p: d["cacheTtls"] for p, d in PROVIDER_DEFINITIONS.items() if "cacheTtls" in d
}
REASONING_MODEL_UNSUPPORTED: Set[str] = set(DATA["reasoningModelUnsupported"])

HOST_ALIAS_PROVIDERS = {
    "aistudio": "google",
    "vertex": "google-vertex",
    "grok": "xai",
    "bfl": "black-forest-labs",
    "moonshot": "moonshotai",
    "alibaba": "alibaba",
    "alibabacloud": "alibaba",
    "dashscope": "alibaba",
    "togetherai": "together",
    "fireworksai": "fireworks",
}


def provider_from_host_alias(alias: str) -> Optional[str]:
    a = alias.lower()
    if a in PROVIDER_PARAMS:
        return a
    return HOST_ALIAS_PROVIDERS.get(a)


def _canonical_host_name(host: str) -> str:
    from ._url import normalize_host_value

    return normalize_host_value(host).lower().split(":")[0]


def _host_matches(host: str, *domains: str) -> bool:
    for d in domains:
        d = d.lower()
        if host == d or host.endswith("." + d):
            return True
    return False


def _has_label(host: str, *labels: str) -> bool:
    parts = host.split(".")
    return any(label.lower() in parts for label in labels)


def _has_label_prefix(host: str, *prefixes: str) -> bool:
    parts = host.split(".")
    return any(part.startswith(p.lower()) for p in prefixes for part in parts)


def _normalize_model(model: str) -> str:
    return js_trim(model).lower()


def _model_leaf(model: str) -> str:
    n = _normalize_model(model)
    slash = n.rfind("/")
    return n[slash + 1:] if slash >= 0 else n


def model_matches_family(model: str, family: str) -> bool:
    name = _model_leaf(model)
    fam = _normalize_model(family)
    if not name or not fam:
        return False
    if name == fam:
        return True
    return name.startswith(fam) and len(name) > len(fam) and name[len(fam)] in "-."


def detect_provider(host: str) -> Optional[str]:
    host = _canonical_host_name(host)
    m = _host_matches
    if m(host, "openrouter", "openrouter.ai"):
        return "openrouter"
    if m(host, "vercel", "gateway.ai.vercel.app", "gateway.ai.vercel.sh"):
        return "vercel"
    if (
        m(host, "bedrock", "amazonaws.com")
        or _has_label_prefix(host, "bedrock")
        or (host.endswith(".api.aws") and _has_label_prefix(host, "bedrock-mantle"))
    ):
        return "bedrock"
    if m(host, "aiplatform.googleapis.com"):
        return "google-vertex"
    table = [
        ("xai", ("xai", "x.ai", "api.x.ai")),
        ("minimax", ("minimax", "api.minimax.io")),
        ("cloudflare", ("cloudflare", "api.cloudflare.com")),
        ("meta", ("meta", "meta.ai", "api.meta.ai")),
        ("groq", ("groq", "groq.com", "api.groq.com")),
        ("fal", ("fal", "fal.run", "fal.ai")),
        ("deepinfra", ("deepinfra", "deepinfra.com")),
        ("black-forest-labs", ("bfl", "bfl.ai", "api.bfl.ai")),
        ("together", ("together", "together.xyz")),
        ("fireworks", ("fireworks", "fireworks.ai")),
        ("deepseek", ("deepseek", "deepseek.com")),
        ("zai", ("zai", "z.ai")),
        ("moonshotai", ("moonshot", "moonshot.ai")),
        ("perplexity", ("perplexity", "perplexity.ai")),
    ]
    for provider, domains in table:
        if m(host, *domains):
            return provider
    if m(host, "alibaba", "aliyuncs.com") or _has_label_prefix(host, "dashscope"):
        return "alibaba"
    table2 = [
        ("cerebras", ("cerebras", "cerebras.ai")),
        ("replicate", ("replicate", "replicate.com")),
        ("prodia", ("prodia", "prodia.com")),
        ("luma", ("luma", "lumalabs.ai")),
    ]
    for provider, domains in table2:
        if m(host, *domains):
            return provider
    if m(host, "bytedance", "volces.com") or _has_label(host, "bytedance"):
        return "bytedance"
    table3 = [
        ("kling", ("kling", "klingai.com")),
        ("elevenlabs", ("elevenlabs", "elevenlabs.io")),
        ("assemblyai", ("assemblyai", "assemblyai.com")),
        ("deepgram", ("deepgram", "deepgram.com")),
        ("gladia", ("gladia", "gladia.io")),
        ("lmnt", ("lmnt", "lmnt.com")),
        ("hume", ("hume", "hume.ai")),
        ("revai", ("revai", "rev.ai")),
        ("baseten", ("baseten", "baseten.co")),
        ("huggingface", ("huggingface", "huggingface.co")),
        ("azure", ("azure", "azure.com")),
        ("openai", ("openai", "openai.com")),
        ("anthropic", ("anthropic", "anthropic.com", "claude.ai")),
        ("google", ("google", "googleapis.com")),
        ("mistral", ("mistral", "mistral.ai")),
        ("cohere", ("cohere", "cohere.com")),
    ]
    for provider, domains in table3:
        if m(host, *domains):
            return provider
    return None


_O_RE = re.compile(r"^o[0-9]+")
_GPT_RE = re.compile(r"^gpt-[5-9]")


def is_reasoning_model(model: str) -> bool:
    name = _model_leaf(model)
    o = _O_RE.match(name)
    g = _GPT_RE.match(name)
    return bool(
        (o and model_matches_family(name, o.group(0)))
        or (g and model_matches_family(name, g.group(0)))
    )


def can_host_openai_models(provider: str) -> bool:
    return provider in ("openai", "azure", "openrouter", "vercel")


def is_gateway_provider(provider: str) -> bool:
    return provider in ("openrouter", "vercel")


_GATEWAY_PREFIXES = {
    "openai": "openai",
    "anthropic": "anthropic",
    "google": "google",
    "vertex": "google",
    "google-vertex": "google",
    "mistral": "mistral",
    "mistralai": "mistral",
    "deepseek": "deepseek",
    "zai": "zai",
    "z-ai": "zai",
    "moonshotai": "moonshotai",
    "cohere": "cohere",
    "xai": "xai",
    "x-ai": "xai",
}


def detect_gateway_sub_provider(model: str) -> Optional[str]:
    slash = model.find("/")
    if slash < 1:
        return None
    return _GATEWAY_PREFIXES.get(_normalize_model(model[:slash]))


_BEDROCK_FAMILIES = ["anthropic", "meta", "amazon", "mistral", "cohere", "ai21"]


def detect_bedrock_model_family(model: str) -> Optional[str]:
    parts = _model_leaf(model).split(".")
    for family in _BEDROCK_FAMILIES:
        if family in parts:
            return family
    return None


def is_bedrock_ergo_model(model: str) -> bool:
    return _model_leaf(model) in ("amazon.ergo-1.0", "us.amazon.ergo-1.0", "global.amazon.ergo-1.0")


def bedrock_supports_caching(model: str) -> bool:
    family = detect_bedrock_model_family(model)
    if family == "anthropic":
        return True
    if family == "amazon":
        parts = _model_leaf(model).split(".")
        idx = parts.index("amazon")
        name = parts[idx + 1] if idx + 1 < len(parts) else None
        if is_bedrock_ergo_model(model):
            return True
        return bool(
            name and model_matches_family(name, "nova")
            and not model_matches_family(name, "nova-2-sonic")
            and not model_matches_family(name, "nova-2-5-sonic")
        )
    return False


_JEV_RE = re.compile(r"^~?typesafe/jev-(?:[0-9]+(?:\.[0-9]+)*(?:-[0-9]{8})?|latest)\Z")


def is_jev_model(model: str) -> bool:
    return bool(_JEV_RE.match(model))
