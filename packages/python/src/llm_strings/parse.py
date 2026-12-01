"""Parse and build ``llm://[label[:apiKey]@]host/model[?params]`` strings."""
from __future__ import annotations

from dataclasses import dataclass, field
from typing import Dict, Optional

from ._url import InvalidUrl, form_urlencode, parse_query, parse_url
from .host_alias import resolve_host_alias


@dataclass
class LlmConnectionConfig:
    raw: str
    host: str
    model: str
    params: Dict[str, str] = field(default_factory=dict)
    host_alias: Optional[str] = None
    label: Optional[str] = None
    api_key: Optional[str] = None


def parse(connection_string: str) -> LlmConnectionConfig:
    """Parse a connection string. Raises ``ValueError`` on invalid input or non-llm schemes."""
    try:
        url = parse_url(connection_string)
    except InvalidUrl:
        raise ValueError("Invalid URL: %r" % connection_string) from None
    if url.scheme != "llm":
        raise ValueError('Invalid scheme: expected "llm://", got "%s://"' % url.scheme)
    res = resolve_host_alias(url.host)
    model = url.pathname[1:] if url.pathname.startswith("/") else url.pathname
    params: Dict[str, str] = {}
    for key, value in parse_query(url.query):
        params[key] = value
    return LlmConnectionConfig(
        raw=connection_string,
        host=res.host,
        host_alias=res.alias,
        model=model,
        label=url.username or None,
        api_key=url.password or None,
        params=params,
    )


def build(
    host: str,
    model: str,
    params: Optional[Dict[str, str]] = None,
    label: Optional[str] = None,
    api_key: Optional[str] = None,
) -> str:
    """Build a connection string; ``host`` may be an alias."""
    resolved = resolve_host_alias(host).host
    auth = ""
    if label or api_key:
        auth = (label or "") + (":" + api_key if api_key else "") + "@"
    query = form_urlencode(list((params or {}).items()))
    return "llm://%s%s/%s%s" % (auth, resolved, model, "?" + query if query else "")
