# llm_strings (Ruby)

Native, dependency-free Ruby port of [`llm-strings`](../../README.md): parse,
normalize and validate LLM connection strings of the form
`llm://[label[:apiKey]@]host/model[?params]`. Works on Ruby >= 2.6.

Download the gem from the [GitHub release](https://github.com/17th-Street-Labs/llm-strings/releases/tag/v1.11.0) and run `gem install ./llm_strings-1.11.0.gem`.

```ruby
require "llm_strings"

cfg = LlmStrings.parse("llm://anthropic/claude-sonnet-5-5?temp=0.7&cache=5m")
cfg.host    # => "api.anthropic.com"
cfg.params  # => {"temp"=>"0.7", "cache"=>"5m"}

result = LlmStrings.normalize(cfg, verbose: true)
result.provider        # => "anthropic"
result.config.params   # provider-specific names
result.changes         # => [#<struct NormalizeChange from=..., to=..., value=..., reason=...>]

LlmStrings.validate("llm://openai/gpt-6.2-sol?effort=none", strict: true).each do |i|
  puts "#{i.severity} #{i.param}: #{i.message}"
end

LlmStrings.build(host: "openai", model: "gpt-6.1-terra", params: { "temp" => "0.5" })
LlmStrings.detect_provider("api.mistral.ai") # => "mistral"
```

`parse` raises `ArgumentError` for non-`llm://` schemes or invalid URLs. Host
aliases honour `LLM_STRINGS_<ALIAS>_HOST` / `LLM_STRINGS_HOST_<ALIAS>`.

## Development

Provider data lives in `packages/spec/data.json`; a copy ships inside the gem
(`lib/llm_strings/data.json`). Refresh it with `scripts/sync_data.sh`. Run
`rake test`; the conformance test runs every case in
`packages/spec/fixtures.json` (or `test/fixtures.json`, or
`$LLM_STRINGS_FIXTURES`) against the TypeScript reference output.
