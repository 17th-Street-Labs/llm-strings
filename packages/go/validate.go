package llmstrings

import (
	"encoding/json"
	"fmt"
	"math"
	"strings"
)

// Severity of a validation issue.
type Severity string

const (
	SeverityError   Severity = "error"
	SeverityWarning Severity = "warning"
)

// ValidationIssue describes a problem with a single param.
type ValidationIssue struct {
	Param    string   `json:"param"`
	Value    string   `json:"value"`
	Message  string   `json:"message"`
	Severity Severity `json:"severity"`
}

// ValidateOptions configures Validate.
type ValidateOptions struct {
	// Strict reports unknown providers/params as errors and promotes warnings to errors.
	Strict bool
}

func parseJSON(v string) (any, bool) {
	var x any
	if err := json.Unmarshal([]byte(v), &x); err != nil {
		return nil, false
	}
	return x, true
}

// jsonType returns the "type" string field of a JSON object value, and whether v is an object.
func jsonType(v any) (typ string, hasString bool, obj map[string]any) {
	m, ok := v.(map[string]any)
	if !ok {
		return "", false, nil
	}
	t, ok := m["type"].(string)
	return t, ok, m
}

func oneOf(v string, list ...string) bool {
	for _, x := range list {
		if v == x {
			return true
		}
	}
	return false
}

func anyFamily(model string, families ...string) bool {
	for _, f := range families {
		if ModelMatchesFamily(model, f) {
			return true
		}
	}
	return false
}

// Validate parses and normalizes connectionString, then checks params against
// provider specs and model-specific rules.
func Validate(connectionString string, opts ValidateOptions) ([]ValidationIssue, error) {
	d := loadData()
	parsed, err := Parse(connectionString)
	if err != nil {
		return nil, err
	}
	res := Normalize(parsed, NormalizeOptions{})
	config, provider, sub := res.Config, res.Provider, res.SubProvider
	issues := []ValidationIssue{}
	strict := opts.Strict
	add := func(param, value, msg string, sev Severity) {
		issues = append(issues, ValidationIssue{param, value, msg, sev})
	}
	errAdd := func(param, value, msg string) { add(param, value, msg, SeverityError) }

	if provider == "" {
		sev := SeverityWarning
		if strict {
			sev = SeverityError
		}
		add("host", config.Host, fmt.Sprintf("Unknown provider for host \"%s\". Validation skipped.", config.Host), sev)
		return issues, nil
	}

	model := config.Model
	effective := provider
	if sub != "" {
		effective = sub
	}
	gatewayDef := d.providers[string(provider)]
	var specs map[string]*paramSpec
	if def := d.providers[string(effective)]; def != nil {
		specs = def.specs
	}

	if provider == "openrouter" && isJevModel(model) {
		for _, key := range config.Params.keys {
			if oneOf(key, "temperature", "top_p", "max_tokens", "max_completion_tokens", "reasoning_effort", "stream") {
				errAdd(key, config.Params.vals[key], fmt.Sprintf("Jev uses the Decisions API and does not support chat generation parameter \"%s\".", key))
			}
		}
	}

	var gatewayReverse map[string]string
	known := map[string]bool{}
	if sub != "" {
		gatewayReverse = map[string]string{}
		for _, c := range gatewayDef.paramKeys {
			gatewayReverse[gatewayDef.params[c]] = c
		}
		subDef := d.providers[string(sub)]
		for _, c := range gatewayDef.paramKeys {
			if _, ok := subDef.params[c]; ok {
				known[gatewayDef.params[c]] = true
			}
		}
	} else {
		for _, v := range gatewayDef.params {
			known[v] = true
		}
	}

	leaf := model
	if i := strings.LastIndexByte(leaf, '/'); i >= 0 {
		leaf = leaf[i+1:]
	}
	leaf, _, _ = strings.Cut(leaf, ":")
	isAstra63 := effective == "openai" && ModelMatchesFamily(leaf, "gpt-6.3-astra")
	isMiniMaxAdaptive := provider == "minimax" && anyFamily(model, "minimax-m4", "minimax-m3.1-flash")
	isGlm53 := effective == "zai" && leaf == "glm-5.3"
	isKimiK3 := effective == "moonshotai" && ModelMatchesFamily(model, "kimi-k3")
	effortVal, ok := config.Params.Get("effort")
	if !ok {
		effortVal, _ = config.Params.Get("reasoning_effort")
	}
	highEffort := oneOf(effortVal, "xhigh", "max")

	isGemini4 := oneOf(string(effective), "google", "google-vertex") && anyFamily(model, "gemini-4-argon", "gemini-4-carbon", "gemini-4-neon", "gemini-4-hydrogen")
	geminiXHigh := anyFamily(model, "gemini-4-neon", "gemini-4-hydrogen")
	isClaude52 := effective == "anthropic" && anyFamily(model, "claude-fable-5-2", "claude-fable-5.2", "claude-mythos-5-2", "claude-mythos-5.2")

	for _, key := range config.Params.keys {
		value := config.Params.vals[key]

		if provider == "meta" && key == "reasoning_effort" {
			fullEffort := oneOf(model, "muse-wonder-1.0", "muse-ember-1.0", "muse-ember-1.1", "muse-spark-1.3")
			limitedEffort := oneOf(model, "muse-spark-1.1", "muse-spark-1.2", "muse-spark-1.2-contributor", "muse-spark-1.3-contributor")
			if (fullEffort && value == "none") || (limitedEffort && oneOf(value, "none", "max")) {
				errAdd(key, value, fmt.Sprintf("Reasoning effort \"%s\" is not supported by %s.", value, model))
				continue
			}
		}

		if provider == "cloudflare" && key == "reasoning_effort" && value == "auto" &&
			oneOf(model, "@cf/deepseek-ai/deepseek-v4.1-flash-1017", "@cf/thinkingmachines/inkling-2-small") {
			continue
		}

		var subSpec *paramSpec
		if sub != "" {
			canonical := key
			if c, ok := gatewayReverse[key]; ok {
				canonical = c
			}
			subDef := d.providers[string(sub)]
			if sk := subDef.params[canonical]; sk != "" {
				subSpec = subDef.specs[sk]
			}
		}
		var gatewayOwn *paramSpec
		if sub != "" && subSpec == nil {
			gatewayOwn = gatewayDef.specs[key]
		}

		if effective == "openai" && (isAstra63 || anyFamily(model, "gpt-6-astra", "gpt-6.1-sol", "gpt-6.2-astra", "gpt-6.2-sol")) && key == "reasoning_effort" &&
			!oneOf(value, "low", "medium", "high", "xhigh", "max") {
			errAdd(key, value, fmt.Sprintf("\"%s\" must be one of [low, medium, high, xhigh, max] for %s, got \"%s\".", key, model, value))
			continue
		}

		if isAstra63 && provider == "openai" && key == "service_tier" && value == "fast" {
			continue
		}

		if isAstra63 && ((oneOf(key, "max_tokens", "max_completion_tokens", "max_output_tokens") && toNumber(value) > 128000) ||
			(provider == "openai" && key == "service_tier" && value == "ultrafast")) {
			errAdd(key, value, fmt.Sprintf("Unsupported %q for GPT-6.3 Astra.", key))
			continue
		}

		if isMiniMaxAdaptive {
			invalid := (key == "reasoning_effort" && oneOf(value, "none", "minimal")) ||
				(key == "reasoning_split" && oneOf(value, "false", "0"))
			if key == "thinking" {
				setting, _ := parseJSON(value)
				typ, _, _ := jsonType(setting)
				invalid = typ != "adaptive"
			}
			if invalid {
				errAdd(key, value, fmt.Sprintf("Unsupported %q for this MiniMax model.", key))
				continue
			}
		}

		if effective == "openai" && ModelMatchesFamily(model, "gpt-6.1-terra") && key == "reasoning_effort" && value == "minimal" {
			errAdd(key, value, `GPT-6.1 Terra does not support "minimal" reasoning effort.`)
			continue
		}

		if isGemini4 {
			if oneOf(key, "thinkingLevel", "reasoning_effort", "thinking_level", "effort") {
				if !oneOf(value, "low", "medium", "high") && !(geminiXHigh && value == "xhigh") {
					message := "Gemini 4 thinking level must be low, medium, or high for this model."
					if geminiXHigh {
						message = "Gemini 4 thinking level must be low, medium, high, or xhigh for this model."
					}
					errAdd(key, value, message)
				}
				continue
			}
			if oneOf(key, "thinkingBudget", "thinking_budget") ||
				(oneOf(key, "maxOutputTokens", "max_tokens", "max_completion_tokens") && toNumber(value) > 1048576) ||
				(geminiXHigh && (oneOf(key, "frequencyPenalty", "frequency_penalty", "presencePenalty", "presence_penalty") ||
					(oneOf(key, "candidateCount", "n") && toNumber(value) > 1))) {
				errAdd(key, value, fmt.Sprintf(`Unsupported "%s" for this Gemini 4 model.`, key))
				continue
			}
		}

		if isClaude52 {
			var setting string
			if oneOf(key, "thinking", "tool_choice") {
				decoded, _ := parseJSON(value)
				setting, _, _ = jsonType(decoded)
			}
			if (key == "thinking" && setting != "adaptive") ||
				(key == "tool_choice" && !oneOf(setting, "auto", "none")) ||
				(key == "temperature" && toNumber(value) != 1) ||
				(key == "top_p" && toNumber(value) != 0.99) || key == "top_k" ||
				(oneOf(key, "max_tokens", "max_completion_tokens") && toNumber(value) > 128000) {
				errAdd(key, value, fmt.Sprintf(`Unsupported "%s" for Claude Fable or Mythos 5.2.`, key))
				continue
			}
		}

		if provider == "alibaba" && ModelMatchesFamily(model, "qwen4-max") && key == "thinking_budget" {
			budget := toNumber(value)
			_, hasEffort := config.Params.Get("reasoning_effort")
			if hasEffort || budget != math.Trunc(budget) || budget > 262144 {
				errAdd(key, value, "Qwen4 Max thinking budget must be an integer from 1 to 262144 and cannot be combined with reasoning effort.")
				continue
			}
		}

		if isGlm53 || isKimiK3 {
			invalid := false
			if key == "thinking" {
				x, ok := parseJSON(value)
				t, _, obj := jsonType(x)
				invalid = !ok || obj == nil || t != "enabled"
			}
			if invalid || (key == "reasoning_effort" && !oneOf(value, "low", "high", "max")) {
				name := "Kimi K3"
				if isGlm53 {
					name = "GLM-5.3"
				}
				errAdd(key, value, name+" always thinks; use enabled thinking and low, high, or max effort.")
				continue
			}
		}

		if isKimiK3 {
			fixed, has := map[string]float64{"temperature": 1, "top_p": 0.95, "n": 1, "presence_penalty": 0, "frequency_penalty": 0}[key]
			if (has && toNumber(value) != fixed) || (key == "max_completion_tokens" && toNumber(value) > 1048576) {
				errAdd(key, value, fmt.Sprintf("Unsupported \"%s\" for Kimi K3; use low/high/max effort, fixed sampling defaults, and at most 1048576 completion tokens.", key))
				continue
			}
		}

		if effective == "anthropic" && anyFamily(model, "claude-haiku-5-5", "claude-haiku-5.5") {
			invalid := false
			if key == "thinking" {
				x, ok := parseJSON(value)
				t, _, obj := jsonType(x)
				if !ok || obj == nil {
					invalid = true
				} else {
					_, b1 := obj["budget_tokens"]
					_, b2 := obj["budgetTokens"]
					invalid = (t != "adaptive" && t != "disabled") || b1 || b2 || (t == "disabled" && highEffort)
				}
			}
			if invalid || (key == "temperature" && toNumber(value) != 1) || (key == "top_p" && toNumber(value) != 0.99) || key == "top_k" {
				errAdd(key, value, "Claude Haiku 5.5 accepts adaptive thinking, or disabled thinking up to high effort; omit sampling parameters (only temperature=1 or top_p=0.99 are accepted).")
				continue
			}
		}

		if effective == "google" && ModelMatchesFamily(model, "gemini-3.8-flash") &&
			(key == "thinkingLevel" || key == "reasoning_effort") && value == "minimal" {
			errAdd(key, value, fmt.Sprintf("\"%s\" does not support \"minimal\" for Gemini 3.8 Flash; use low, medium, or high.", key))
			continue
		}

		if effective == "xai" && ModelMatchesFamily(model, "grok-4.7") {
			if key == "reasoning_effort" && !oneOf(value, "low", "medium", "high", "xhigh") {
				errAdd(key, value, "Grok 4.7 reasoning effort must be low, medium, high, or xhigh.")
				continue
			}
			if key == "logprobs" || key == "top_logprobs" {
				sev := SeverityWarning
				if strict {
					sev = SeverityError
				}
				add(key, value, fmt.Sprintf("Grok 4.7 ignores \"%s\".", key), sev)
				continue
			}
		}

		if effective == "anthropic" && anyFamily(model, "claude-fable-5-1", "claude-opus-5-5") && key == "thinking" {
			x, ok := parseJSON(value)
			t, _, obj := jsonType(x)
			if !ok || obj == nil || t != "adaptive" {
				errAdd(key, value, "This Claude model requires adaptive thinking; use thinking={\"type\":\"adaptive\"} or omit it.")
				continue
			}
		}

		if effective == "anthropic" && anyFamily(model, "claude-sonnet-5-5", "claude-sonnet-5.5") {
			if key == "thinking" || key == "tool_choice" {
				x, _ := parseJSON(value)
				t, _, obj := jsonType(x)
				var bad bool
				if key == "thinking" {
					bad = (t != "adaptive" && t != "between_tools") ||
						(t == "between_tools" && (len(obj) != 1 || highEffort))
				} else {
					bad = t != "auto" && t != "none"
				}
				if bad {
					if key == "thinking" {
						errAdd(key, value, "Claude Sonnet 5.5 accepts adaptive thinking, or between_tools at low, medium, or high effort.")
					} else {
						errAdd(key, value, "Claude Sonnet 5.5 accepts tool_choice types \"auto\" and \"none\".")
					}
					continue
				}
			}
			if (key == "temperature" && value != "1") || (key == "top_p" && value != "1") || key == "top_k" {
				errAdd(key, value, fmt.Sprintf("Claude Sonnet 5.5 does not accept a non-default \"%s\".", key))
				continue
			}
		}

		if provider == "bedrock" {
			family := DetectBedrockModelFamily(model)
			if key == "topK" && family != "" && family != "anthropic" && family != "cohere" && family != "mistral" {
				errAdd(key, value, fmt.Sprintf("\"topK\" is not supported by %s models on Bedrock.", family))
				continue
			}
			if key == "cache_ttl" && isBedrockErgoModel(model) {
				errAdd(key, value, "Use cache=true for Amazon Ergo. Bedrock sets the cache TTL.")
				continue
			}
			if key == "cache_control" && !BedrockSupportsCaching(model) {
				shown := family
				if shown == "" {
					shown = "unknown"
				}
				errAdd(key, value, fmt.Sprintf("Explicit prompt caching is not supported for Bedrock %s models.", shown))
				continue
			}
		}

		specHere := specs[key]
		if !known[key] && specHere == nil && gatewayOwn == nil {
			if strict {
				errAdd(key, value, fmt.Sprintf("Unknown param \"%s\" for %s.", key, effective))
			}
			continue
		}

		spec := subSpec
		if spec == nil {
			spec = gatewayOwn
		}
		if spec == nil {
			spec = specHere
		}
		if spec == nil {
			continue
		}

		if (effective == "anthropic" || (provider == "bedrock" && DetectBedrockModelFamily(model) == "anthropic")) &&
			(key == "temperature" || key == "top_p" || key == "topP") {
			other := "temperature"
			if key == "temperature" {
				other = "top_p"
				if provider == "bedrock" {
					other = "topP"
				}
			}
			if _, has := config.Params.Get(other); key == "temperature" && has {
				errAdd(key, value, fmt.Sprintf("Cannot specify both \"temperature\" and \"%s\" for Anthropic models.", other))
			}
		}

		switch spec.Type {
		case "number":
			num := toNumber(value)
			if math.IsNaN(num) {
				errAdd(key, value, fmt.Sprintf("\"%s\" should be a number, got \"%s\".", key, value))
				continue
			}
			if spec.Min != nil && num < *spec.Min {
				errAdd(key, value, fmt.Sprintf("\"%s\" must be >= %s, got %s.", key, fmtNumber(*spec.Min), fmtNumber(num)))
			}
			if spec.Max != nil && num > *spec.Max {
				errAdd(key, value, fmt.Sprintf("\"%s\" must be <= %s, got %s.", key, fmtNumber(*spec.Max), fmtNumber(num)))
			}
		case "boolean":
			if !oneOf(value, "true", "false", "0", "1") {
				errAdd(key, value, fmt.Sprintf("\"%s\" should be a boolean (true/false), got \"%s\".", key, value))
			}
		case "json":
			if _, ok := parseJSON(value); !ok {
				errAdd(key, value, fmt.Sprintf("\"%s\" should be valid JSON.", key))
			}
		case "string[]":
			ok := true
			if strings.HasPrefix(jsTrim(value), "[") {
				x, valid := parseJSON(value)
				arr, isArr := x.([]any)
				ok = valid && isArr
				for _, it := range arr {
					if _, isStr := it.(string); !isStr {
						ok = false
					}
				}
			}
			if !ok {
				errAdd(key, value, fmt.Sprintf("\"%s\" should be a JSON array of strings.", key))
			}
		case "string":
			if spec.Values != nil && !oneOf(value, spec.Values...) {
				errAdd(key, value, fmt.Sprintf("\"%s\" must be one of [%s], got \"%s\".", key, strings.Join(spec.Values, ", "), value))
			}
		}
	}
	return issues, nil
}
