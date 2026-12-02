# llm-strings (Python)

Native, stdlib-only Python port of [`llm-strings`](../../README.md): parse,
normalize and validate LLM connection strings of the form
`llm://[label[:apiKey]@]host/model[?params]`. Requires Python >= 3.9.

Download the wheel from the [GitHub release](https://github.com/17th-Street-Labs/llm-strings/releases/tag/v1.12.0) and run `pip install ./llm_strings_config-1.12.0-py3-none-any.whl`.

```python
import llm_strings as ls

cfg = ls.parse("llm://anthropic/claude-sonnet-5-5?temp=0.7&cache=5m")
cfg.host, cfg.model, cfg.params      # 'api.anthropic.com', 'claude-sonnet-5-5', {...}

result = ls.normalize(cfg, verbose=True)
result.provider                      # 'anthropic'
result.config.params                 # provider-specific names
result.changes                       # [NormalizeChange(from_, to, value, reason), ...]

for issue in ls.validate("llm://openai/gpt-6.2-sol?effort=none", strict=True):
    print(issue.severity, issue.param, issue.message)

ls.build("openai", "gpt-6.1-terra", {"temp": "0.5"})   # 'llm://api.openai.com/gpt-6.1-terra?temp=0.5'
ls.detect_provider("api.mistral.ai")             # 'mistral'
```

`parse` raises `ValueError` for non-`llm://` schemes or invalid URLs.
Host aliases honour `LLM_STRINGS_<ALIAS>_HOST` / `LLM_STRINGS_HOST_<ALIAS>`.

## Development

Provider data lives in `packages/spec/data.json`; a copy ships inside the
package (`src/llm_strings/data.json`). Refresh it with
`python scripts/sync_data.py`. Run tests with `pytest`; the conformance test
runs every case in `packages/spec/fixtures.json` (or `tests/fixtures.json`, or
`$LLM_STRINGS_FIXTURES`) against the TypeScript reference output.
