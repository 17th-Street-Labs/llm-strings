"""Runs every shared fixture (generated from the TypeScript reference)."""
import json
import os
from pathlib import Path

import pytest

import llm_strings as ls

HERE = Path(__file__).resolve().parent
CANDIDATES = [
    os.environ.get("LLM_STRINGS_FIXTURES", ""),
    str(HERE / "fixtures.json"),
    str(HERE.parent.parent / "spec" / "fixtures.json"),
]
FIXTURES_PATH = next((Path(p) for p in CANDIDATES if p and Path(p).is_file()), None)


def cfg_dict(c):
    d = {"raw": c.raw, "host": c.host}
    if c.host_alias is not None:
        d["hostAlias"] = c.host_alias
    d["model"] = c.model
    if c.label is not None:
        d["label"] = c.label
    if c.api_key is not None:
        d["apiKey"] = c.api_key
    d["params"] = dict(c.params)
    return d


def issues(items):
    return [
        {"param": i.param, "value": i.value, "message": i.message, "severity": i.severity}
        for i in items
    ]


def check(case):
    s = case["input"]
    if "error" in case:
        with pytest.raises(ValueError):
            ls.parse(s)
        return
    parsed = ls.parse(s)
    assert cfg_dict(parsed) == case["parse"]
    n = ls.normalize(parsed, verbose=True)
    exp = case["normalize"]
    assert cfg_dict(n.config) == exp["config"]
    assert n.provider == exp["provider"]
    assert n.sub_provider == exp["subProvider"]
    assert [
        {"from": c.from_, "to": c.to, "value": c.value, "reason": c.reason} for c in n.changes
    ] == exp["changes"]
    assert issues(ls.validate(s)) == case["validate"]
    assert issues(ls.validate(s, strict=True)) == case["validateStrict"]


@pytest.mark.skipif(FIXTURES_PATH is None, reason="fixtures.json not found")
def test_all_fixtures():
    cases = json.loads(FIXTURES_PATH.read_text(encoding="utf-8"))
    failures = []
    for case in cases:
        try:
            check(case)
        except AssertionError as e:
            failures.append((case["input"], str(e)[:300]))
    print("fixtures: %d, failed: %d" % (len(cases), len(failures)))
    assert not failures, failures[:5]


def test_build_roundtrip():
    s = ls.build("openai", "gpt-4o", {"temp": "0.7", "stop": "a b"}, label="app", api_key="k")
    assert s == "llm://app:k@api.openai.com/gpt-4o?temp=0.7&stop=a+b"
    c = ls.parse(s)
    assert (c.label, c.api_key, c.params["stop"]) == ("app", "k", "a b")


def test_non_llm_scheme():
    with pytest.raises(ValueError):
        ls.parse("https://api.openai.com/x")


def test_js_number_semantics():
    from llm_strings._js import fmt_num, js_number

    assert js_number("") == 0 and js_number("0x10") == 16 and js_number(" 5 ") == 5
    assert js_number("1_0") != js_number("1_0") and js_number("nan") != js_number("nan")
    assert fmt_num(1e21) == "1e+21" and fmt_num(1e-7) == "1e-7" and fmt_num(1e16) == "10000000000000000"
