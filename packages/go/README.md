# llm-strings (Go)

Native Go port of [`llm-strings`](https://github.com/justsml/llm-strings): parse, build,
normalize and validate LLM connection strings.

With Go modules, run `go get github.com/justsml/llm-strings/packages/go@v1.12.0`.

```
llm://[label[:apiKey]@]host/model[?params]
```

```go
import llmstrings "github.com/justsml/llm-strings/packages/go"

cfg, err := llmstrings.Parse("llm://anthropic/claude-sonnet-5-5?temp=1&cache=5m")
if err != nil { /* non-llm scheme or invalid URL */ }

n := llmstrings.Normalize(cfg, llmstrings.NormalizeOptions{Verbose: true})
fmt.Println(n.Provider, n.Config.Params.Keys()) // provider-specific param names
for _, c := range n.Changes { fmt.Println(c.Reason) }

issues, _ := llmstrings.Validate("llm://openai/gpt-6.2-sol?effort=none", llmstrings.ValidateOptions{Strict: true})
```

API: `Parse`, `Build`, `ResolveHostAlias`, `DetectProvider`, `Normalize`, `Validate`
(plus helpers such as `IsReasoningModel`). Host aliases honor `LLM_STRINGS_<ALIAS>_HOST`
overrides. Provider data is embedded from `data/data.json`; refresh it from the shared spec
with `make sync`.

## Tests

`go test ./...` runs every case in `../spec/fixtures.json` (generated from the TypeScript
reference) and requires 100% agreement.
