# llm-strings (Rust)

Native Rust port of [`llm-strings`](https://github.com/justsml/llm-strings): parse, build,
normalize and validate LLM connection strings.

Install the library dependency with `cargo add llm-strings@1.11.0` once it is available on crates.io. The [GitHub release](https://github.com/17th-Street-Labs/llm-strings/releases/tag/v1.11.0) also contains the packaged crate.

```
llm://[label[:apiKey]@]host/model[?params]
```

```rust
use llm_strings::{parse, normalize, validate, NormalizeOptions, ValidateOptions};

let cfg = parse("llm://anthropic/claude-sonnet-5-5?temp=1&cache=5m")?;
let n = normalize(&cfg, &NormalizeOptions { verbose: true });
println!("{:?} {:?}", n.provider, n.config.params);   // provider-specific names
for c in &n.changes { println!("{}", c.reason); }

let issues = validate("llm://openai/gpt-6.2-sol?effort=none", &ValidateOptions { strict: true })?;
```

API: `parse`, `build`, `resolve_host_alias`, `detect_provider`, `normalize`, `validate`
(plus model helpers such as `is_reasoning_model`). Host aliases honor
`LLM_STRINGS_<ALIAS>_HOST` overrides. Provider data is embedded from `data/data.json`;
refresh it from the shared spec with `make sync`.

## Tests

`cargo test` runs every case in `../spec/fixtures.json` (generated from the TypeScript
reference) and requires 100% agreement.
