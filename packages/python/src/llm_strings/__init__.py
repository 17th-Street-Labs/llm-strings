"""llm-strings: parse, normalize and validate LLM connection strings."""
from .host_alias import HOST_ALIASES, HostResolution, resolve_host_alias
from .normalize import NormalizeChange, NormalizeResult, normalize
from .parse import LlmConnectionConfig, build, parse
from .providers import (
    ALIASES,
    PARAM_SPECS,
    PROVIDER_PARAMS,
    detect_bedrock_model_family,
    detect_provider,
)
from .validate import ValidationIssue, validate

parse_llm_string = parse

__all__ = [
    "ALIASES",
    "HOST_ALIASES",
    "HostResolution",
    "LlmConnectionConfig",
    "NormalizeChange",
    "NormalizeResult",
    "PARAM_SPECS",
    "PROVIDER_PARAMS",
    "ValidationIssue",
    "build",
    "detect_bedrock_model_family",
    "detect_provider",
    "normalize",
    "parse",
    "parse_llm_string",
    "resolve_host_alias",
    "validate",
]
