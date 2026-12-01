"""Host alias resolution (``openai`` -> ``api.openai.com``)."""
from __future__ import annotations

import os
from dataclasses import dataclass
from typing import Mapping, Optional

from ._data import DATA
from ._url import normalize_host_value

HOST_ALIASES = dict(DATA["hostAliases"])


@dataclass
class HostResolution:
    host: str
    alias: Optional[str] = None


def resolve_host_alias(
    host: str, env: Optional[Mapping[str, str]] = None
) -> HostResolution:
    """Resolve provider shorthands, honouring ``LLM_STRINGS_<ALIAS>_HOST`` overrides."""
    if env is None:
        env = os.environ
    key = host.lower()
    if key not in HOST_ALIASES:
        return HostResolution(host)
    upper = key.upper()
    override = env.get("LLM_STRINGS_%s_HOST" % upper)
    if override is None:
        override = env.get("LLM_STRINGS_HOST_%s" % upper)
    value = override if override is not None and override.strip() else HOST_ALIASES[key]
    return HostResolution(normalize_host_value(value), key)
