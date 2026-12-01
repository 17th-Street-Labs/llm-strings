"""Helpers that reproduce JavaScript semantics (Number(), JSON.parse, trim)."""
from __future__ import annotations

import json
import math
import re
from decimal import Decimal
from typing import Any

# ECMAScript WhiteSpace + LineTerminator
JS_WS = (
    "\t\n\x0b\x0c\r          "
    "        　﻿"
)

_DEC = re.compile(r"^[+-]?(?:[0-9]+\.?[0-9]*|\.[0-9]+)(?:[eE][+-]?[0-9]+)?\Z")
_RADIX = {"x": 16, "o": 8, "b": 2}
_RADIX_RE = re.compile(r"^0([xXoObB])([0-9a-zA-Z]+)\Z")


def js_trim(s: str) -> str:
    return s.strip(JS_WS)


def js_number(s: str) -> float:
    """Equivalent of JavaScript ``Number(string)``; returns NaN when invalid."""
    t = js_trim(s)
    if t == "":
        return 0.0
    m = _RADIX_RE.match(t)
    if m:
        try:
            n = int(m.group(2), _RADIX[m.group(1).lower()])
        except ValueError:
            return math.nan
        try:
            return float(n)
        except OverflowError:
            return math.inf
    if t in ("Infinity", "+Infinity"):
        return math.inf
    if t == "-Infinity":
        return -math.inf
    if _DEC.match(t):
        return float(t)
    return math.nan


def fmt_num(x: Any) -> str:
    """Format a number like JavaScript's ``String(number)``."""
    x = float(x)
    if x != x:
        return "NaN"
    if x == math.inf:
        return "Infinity"
    if x == -math.inf:
        return "-Infinity"
    if x == 0:
        return "0"
    sign = "-" if x < 0 else ""
    tup = Decimal(repr(abs(x))).as_tuple()
    digits = list(tup.digits)
    exp = tup.exponent
    while len(digits) > 1 and digits[-1] == 0:
        digits.pop()
        exp += 1
    ds = "".join(map(str, digits))
    k = len(ds)
    n = k + exp
    if k <= n <= 21:
        out = ds + "0" * (n - k)
    elif 0 < n <= 21:
        out = ds[:n] + "." + ds[n:]
    elif -6 < n <= 0:
        out = "0." + "0" * (-n) + ds
    else:
        e = n - 1
        es = ("+" if e >= 0 else "-") + str(abs(e))
        out = ds + "e" + es if k == 1 else ds[0] + "." + ds[1:] + "e" + es
    return sign + out


def _no_const(name: str) -> Any:
    raise ValueError("invalid JSON constant " + name)


def json_parse(s: str) -> Any:
    """Strict ``JSON.parse``; raises ValueError on invalid input."""
    return json.loads(s, parse_constant=_no_const)
