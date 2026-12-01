package llmstrings

import "fmt"

// NormalizeChange records one transformation (collected only in verbose mode).
type NormalizeChange struct {
	From   string `json:"from"`
	To     string `json:"to"`
	Value  string `json:"value"`
	Reason string `json:"reason"`
}

// NormalizeOptions configures Normalize.
type NormalizeOptions struct {
	// Verbose includes a detailed change log in the result.
	Verbose bool
}

// NormalizeResult is the output of Normalize.
type NormalizeResult struct {
	Config *Config
	// Provider is "" when the host is not recognized.
	Provider Provider
	// SubProvider is the underlying provider extracted from a gateway model prefix.
	SubProvider Provider
	Changes     []NormalizeChange
}

func isDuration(v string) bool {
	if len(v) < 2 || (v[len(v)-1] != 'm' && v[len(v)-1] != 'h') {
		return false
	}
	return isDigits(v[:len(v)-1])
}

// Normalize expands aliases, maps canonical param names to provider-specific ones,
// rewrites cache params, and applies OpenAI reasoning-model rules.
func Normalize(config *Config, opts NormalizeOptions) *NormalizeResult {
	d := loadData()
	verbose := opts.Verbose
	provider := Provider("")
	if config.HostAlias != "" {
		provider = ProviderFromHostAlias(config.HostAlias)
	}
	if provider == "" {
		provider = DetectProvider(config.Host)
	}
	var sub Provider
	if provider != "" && IsGatewayProvider(provider) {
		sub = DetectGatewaySubProvider(config.Model)
	}
	model := config.Model
	changes := []NormalizeChange{}
	params := NewParams()

	// Last value wins, as with Object.fromEntries.
	effort, hasEffort := "", false
	for _, k := range config.Params.keys {
		name := k
		if a, ok := d.paramAliases[k]; ok && a != "" {
			name = a
		}
		if name == "effort" {
			effort, hasEffort = config.Params.vals[k], true
		}
	}
	supportsNoReasoning := ModelMatchesFamily(model, "gpt-6-sol") || ModelMatchesFamily(model, "gpt-6-luna") || ModelMatchesFamily(model, "gpt-6.1-terra")
	def := d.providers[string(provider)]

	for _, rawKey := range config.Params.keys {
		value := config.Params.vals[rawKey]
		key := rawKey

		if c, ok := d.paramAliases[key]; ok && c != "" {
			if verbose {
				changes = append(changes, NormalizeChange{key, c, value, fmt.Sprintf("alias: \"%s\" → \"%s\"", key, c)})
			}
			key = c
		}

		if key == "cache" && def != nil {
			cacheValue := def.cacheValue
			if provider == "bedrock" && !BedrockSupportsCaching(model) {
				cacheValue = ""
			}
			if cacheValue == "" {
				if verbose {
					changes = append(changes, NormalizeChange{"cache", "(dropped)", value,
						fmt.Sprintf("%s does not use a cache param for this model (caching is automatic or unsupported)", provider)})
				}
				continue
			}
			isBool := value == "true" || value == "1" || value == "yes"
			dur := isDuration(value)
			if isBool || dur {
				providerKey := "cache"
				if pk := def.params["cache"]; pk != "" {
					providerKey = pk
				}
				if verbose {
					changes = append(changes, NormalizeChange{"cache", providerKey, cacheValue,
						fmt.Sprintf("cache=%s → %s=%s for %s", value, providerKey, cacheValue, provider)})
				}
				params.Set(providerKey, cacheValue)
				if dur && def.hasTTLs {
					if verbose {
						changes = append(changes, NormalizeChange{"cache", "cache_ttl", value,
							fmt.Sprintf("cache=%s → cache_ttl=%s for %s", value, value, provider)})
					}
					params.Set("cache_ttl", value)
				}
				continue
			}
		}

		if def != nil {
			if pk := def.params[key]; pk != "" && pk != key {
				if verbose {
					changes = append(changes, NormalizeChange{key, pk, value,
						fmt.Sprintf("%s uses \"%s\" instead of \"%s\"", provider, pk, key)})
				}
				key = pk
			}
		}

		if provider == "moonshotai" && ModelMatchesFamily(model, "kimi-k3") && key == "max_tokens" {
			if verbose {
				changes = append(changes, NormalizeChange{key, "max_completion_tokens", value,
					"Kimi K3 uses max_completion_tokens instead of max_tokens"})
			}
			key = "max_completion_tokens"
		}

		openAIReasoning := provider != "" && CanHostOpenAIModels(provider) && IsReasoningModel(model)

		if openAIReasoning && key == "max_tokens" {
			if verbose {
				changes = append(changes, NormalizeChange{"max_tokens", "max_completion_tokens", value,
					"OpenAI reasoning models use max_completion_tokens instead of max_tokens"})
			}
			key = "max_completion_tokens"
		}

		isGPT6Unsupported := false
		if key == "top_logprobs" || key == "logprobs" {
			for _, f := range []string{"gpt-6-astra", "gpt-6.1-sol", "gpt-6.2-astra", "gpt-6.2-sol", "gpt-6-sol", "gpt-6-luna", "gpt-6.1-terra"} {
				if ModelMatchesFamily(model, f) {
					isGPT6Unsupported = true
				}
			}
		}
		exempt := supportsNoReasoning && hasEffort && effort == "none" &&
			(key == "temperature" || key == "top_p" || key == "top_logprobs" || key == "logprobs")

		if openAIReasoning && !exempt && (d.reasoningUnsupported[key] || isGPT6Unsupported) {
			if verbose {
				changes = append(changes, NormalizeChange{key, "(dropped)", value,
					fmt.Sprintf("%s reasoning model \"%s\" does not support \"%s\"", provider, model, key)})
			}
			continue
		}

		params.Set(key, value)
	}

	out := *config
	out.Params = *params
	return &NormalizeResult{Config: &out, Provider: provider, SubProvider: sub, Changes: changes}
}
