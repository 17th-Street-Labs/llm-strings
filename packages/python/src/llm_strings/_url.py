"""Minimal WHATWG-style URL parsing for non-special schemes such as ``llm:``."""
from __future__ import annotations

import re
from dataclasses import dataclass
from typing import List, Tuple

from ._js import JS_WS

_C0_SPACE_TRIM = "".join(chr(i) for i in range(0x21))
_SCHEME_RE = re.compile(r"^([A-Za-z][A-Za-z0-9+.\-]*):")

_USERINFO_ENC = set(" \"#<>?`{}/:;=@[\\]^|")
_PATH_ENC = set(" \"#<>?`{}")
_FORBIDDEN_HOST = set("\x00\t\n\r #/:<>?@[\\]^|")


class InvalidUrl(ValueError):
    pass


def _encode(s: str, special: set) -> str:
    out = []
    for ch in s:
        o = ord(ch)
        if o < 0x20 or o >= 0x7F or ch in special:
            out.append("".join("%%%02X" % b for b in ch.encode("utf-8", "surrogatepass")))
        else:
            out.append(ch)
    return "".join(out)


@dataclass
class ParsedUrl:
    scheme: str  # without trailing colon, lowercased
    username: str
    password: str
    host: str  # includes port when present
    pathname: str
    query: str  # raw, no leading '?'


def parse_url(text: str) -> ParsedUrl:
    s = text.strip(_C0_SPACE_TRIM)
    s = s.replace("\t", "").replace("\n", "").replace("\r", "")
    m = _SCHEME_RE.match(s)
    if not m:
        raise InvalidUrl("Invalid URL")
    scheme = m.group(1).lower()
    rest = s[m.end():]
    frag = rest.find("#")
    if frag >= 0:
        rest = rest[:frag]
    query = ""
    q = rest.find("?")
    if q >= 0:
        query = rest[q + 1:]
        rest = rest[:q]
    username = password = host = ""
    if rest.startswith("//"):
        rest = rest[2:]
        slash = rest.find("/")
        authority, path = (rest, "") if slash < 0 else (rest[:slash], rest[slash:])
        at = authority.rfind("@")
        hostport = authority
        if at >= 0:
            userinfo, hostport = authority[:at], authority[at + 1:]
            colon = userinfo.find(":")
            if colon >= 0:
                username, password = userinfo[:colon], userinfo[colon + 1:]
            else:
                username = userinfo
            username = _encode(username, _USERINFO_ENC)
            password = _encode(password, _USERINFO_ENC)
        host = _parse_host_port(hostport)
        if host == "" and (at >= 0 or ":" in hostport):
            raise InvalidUrl("Invalid URL")
    elif rest.startswith("/"):
        path = rest
    else:
        # opaque path
        return ParsedUrl(scheme, "", "", "", _encode(rest, set()), query)
    return ParsedUrl(scheme, username, password, host, _parse_path(path), query)


def _parse_host_port(hostport: str) -> str:
    if hostport.startswith("["):
        end = hostport.find("]")
        if end < 0:
            raise InvalidUrl("Invalid URL")
        hostname, portpart = hostport[: end + 1].lower(), hostport[end + 1:]
        if portpart and not portpart.startswith(":"):
            raise InvalidUrl("Invalid URL")
        portpart = portpart[1:] if portpart else ""
    else:
        colon = hostport.find(":")
        if colon >= 0:
            hostname, portpart = hostport[:colon], hostport[colon + 1:]
        else:
            hostname, portpart = hostport, ""
        for ch in hostname:
            if ch in _FORBIDDEN_HOST:
                raise InvalidUrl("Invalid URL")
        hostname = _encode(hostname, set())
    port = ""
    if portpart:
        if not re.fullmatch(r"[0-9]+", portpart) or int(portpart) > 65535:
            raise InvalidUrl("Invalid URL")
        port = str(int(portpart))
    return hostname + (":" + port if port else "")


def _parse_path(path: str) -> str:
    if path == "":
        return ""
    segs = path[1:].split("/")
    out: List[str] = []
    for i, seg in enumerate(segs):
        last = i == len(segs) - 1
        low = seg.lower()
        if low in ("..", ".%2e", "%2e.", "%2e%2e"):
            if out:
                out.pop()
            if last:
                out.append("")
        elif low in (".", "%2e"):
            if last:
                out.append("")
        else:
            out.append(_encode(seg, _PATH_ENC))
    return "/" + "/".join(out)


def normalize_host_value(value: str) -> str:
    trimmed = value.strip(JS_WS)
    if not trimmed:
        return trimmed
    if "://" in trimmed:
        try:
            return parse_url(trimmed).host
        except InvalidUrl:
            pass
    if trimmed.startswith("//"):
        trimmed = trimmed[2:]
    return trimmed.split("/")[0]


def _pct_decode(s: str) -> str:
    s = s.replace("+", " ")
    b = bytearray()
    i = 0
    raw = s.encode("utf-8", "surrogatepass")
    n = len(raw)
    while i < n:
        c = raw[i]
        if c == 0x25 and i + 2 < n and _is_hex(raw[i + 1]) and _is_hex(raw[i + 2]):
            b.append(int(raw[i + 1:i + 3], 16))
            i += 3
        else:
            b.append(c)
            i += 1
    return b.decode("utf-8", "replace")


def _is_hex(c: int) -> bool:
    return (48 <= c <= 57) or (65 <= c <= 70) or (97 <= c <= 102)


def parse_query(query: str) -> List[Tuple[str, str]]:
    pairs: List[Tuple[str, str]] = []
    for part in query.split("&"):
        if part == "":
            continue
        eq = part.find("=")
        name, value = (part, "") if eq < 0 else (part[:eq], part[eq + 1:])
        pairs.append((_pct_decode(name), _pct_decode(value)))
    return pairs


def form_urlencode(pairs: List[Tuple[str, str]]) -> str:
    def enc(s: str) -> str:
        out = []
        for b in s.encode("utf-8", "replace"):
            ch = chr(b)
            if ch.isascii() and (ch.isalnum() or ch in "*-._"):
                out.append(ch)
            elif ch == " ":
                out.append("+")
            else:
                out.append("%%%02X" % b)
        return "".join(out)

    return "&".join("%s=%s" % (enc(k), enc(v)) for k, v in pairs)
