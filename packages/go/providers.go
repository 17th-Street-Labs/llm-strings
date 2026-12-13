package llmstrings

import (
	"os"
	"strings"
)

func normalizeHostValue(value string) string {
	t := jsTrim(value)
	if t == "" {
		return ""
	}
	if i := strings.Index(t, "://"); i >= 0 {
		rest := t[i+3:]
		if j := strings.IndexAny(rest, "/?#"); j >= 0 {
			rest = rest[:j]
		}
		return rest
	}
	t = strings.TrimPrefix(t, "//")
	h, _, _ := strings.Cut(t, "/")
	return h
}

// ResolveHostAlias expands short host aliases (openai, anthropic, ...) to hostnames.
// It honors LLM_STRINGS_<ALIAS>_HOST and LLM_STRINGS_HOST_<ALIAS> overrides.
// The returned alias is empty when host was not an alias.
func ResolveHostAlias(host string) (resolved, alias string) {
	key := strings.ToLower(host)
	def, ok := loadData().hostAliases[key]
	if !ok {
		return host, ""
	}
	upper := strings.ToUpper(key)
	over, set := os.LookupEnv("LLM_STRINGS_" + upper + "_HOST")
	if !set {
		over, _ = os.LookupEnv("LLM_STRINGS_HOST_" + upper)
	}
	if jsTrim(over) == "" {
		over = def
	}
	return normalizeHostValue(over), key
}

// Provider identifies an LLM provider (e.g. "openai"). The empty string means unknown.
type Provider string

// ProviderFromHostAlias returns the provider named by a host alias, or "".
func ProviderFromHostAlias(alias string) Provider {
	a := strings.ToLower(alias)
	if _, ok := loadData().providers[a]; ok {
		return Provider(a)
	}
	switch a {
	case "aistudio":
		return "google"
	case "vertex":
		return "google-vertex"
	case "grok":
		return "xai"
	case "bfl":
		return "black-forest-labs"
	case "moonshot":
		return "moonshotai"
	case "alibaba", "alibabacloud", "dashscope":
		return "alibaba"
	case "togetherai":
		return "together"
	case "fireworksai":
		return "fireworks"
	}
	return ""
}

func canonicalHostName(host string) string {
	h := strings.ToLower(normalizeHostValue(host))
	h, _, _ = strings.Cut(h, ":")
	return h
}

func hostMatches(host string, domains ...string) bool {
	for _, d := range domains {
		if host == d || strings.HasSuffix(host, "."+d) {
			return true
		}
	}
	return false
}

func hostHasLabel(host string, labels ...string) bool {
	for _, l := range strings.Split(host, ".") {
		for _, want := range labels {
			if l == want {
				return true
			}
		}
	}
	return false
}

func hostHasLabelPrefix(host string, prefixes ...string) bool {
	for _, l := range strings.Split(host, ".") {
		for _, p := range prefixes {
			if strings.HasPrefix(l, p) {
				return true
			}
		}
	}
	return false
}

func modelLeafName(model string) string {
	n := strings.ToLower(strings.TrimFunc(model, isJSSpace))
	if i := strings.LastIndexByte(n, '/'); i >= 0 {
		return n[i+1:]
	}
	return n
}

// ModelMatchesFamily reports whether the model's leaf name is family, or family followed by '-' or '.'.
func ModelMatchesFamily(model, family string) bool {
	name := modelLeafName(model)
	fam := strings.ToLower(strings.TrimFunc(family, isJSSpace))
	if name == "" || fam == "" {
		return false
	}
	if name == fam {
		return true
	}
	return strings.HasPrefix(name, fam) && len(name) > len(fam) && (name[len(fam)] == '-' || name[len(fam)] == '.')
}

var hostRules = []struct {
	provider Provider
	domains  []string
}{
	{"xai", []string{"xai", "x.ai", "api.x.ai"}},
	{"minimax", []string{"minimax", "api.minimax.io"}},
	{"cloudflare", []string{"cloudflare", "api.cloudflare.com"}},
	{"meta", []string{"meta", "meta.ai", "api.meta.ai"}},
	{"groq", []string{"groq", "groq.com", "api.groq.com"}},
	{"fal", []string{"fal", "fal.run", "fal.ai"}},
	{"deepinfra", []string{"deepinfra", "deepinfra.com"}},
	{"black-forest-labs", []string{"bfl", "bfl.ai", "api.bfl.ai"}},
	{"together", []string{"together", "together.xyz"}},
	{"fireworks", []string{"fireworks", "fireworks.ai"}},
	{"deepseek", []string{"deepseek", "deepseek.com"}},
	{"zai", []string{"zai", "z.ai"}},
	{"moonshotai", []string{"moonshot", "moonshot.ai"}},
	{"perplexity", []string{"perplexity", "perplexity.ai"}},
}

var hostRules2 = []struct {
	provider Provider
	domains  []string
}{
	{"cerebras", []string{"cerebras", "cerebras.ai"}},
	{"replicate", []string{"replicate", "replicate.com"}},
	{"prodia", []string{"prodia", "prodia.com"}},
	{"luma", []string{"luma", "lumalabs.ai"}},
}

var hostRules3 = []struct {
	provider Provider
	domains  []string
}{
	{"kling", []string{"kling", "klingai.com"}},
	{"elevenlabs", []string{"elevenlabs", "elevenlabs.io"}},
	{"assemblyai", []string{"assemblyai", "assemblyai.com"}},
	{"deepgram", []string{"deepgram", "deepgram.com"}},
	{"gladia", []string{"gladia", "gladia.io"}},
	{"lmnt", []string{"lmnt", "lmnt.com"}},
	{"hume", []string{"hume", "hume.ai"}},
	{"revai", []string{"revai", "rev.ai"}},
	{"baseten", []string{"baseten", "baseten.co"}},
	{"huggingface", []string{"huggingface", "huggingface.co"}},
	{"azure", []string{"azure", "azure.com"}},
	{"openai", []string{"openai", "openai.com"}},
	{"anthropic", []string{"anthropic", "anthropic.com", "claude.ai"}},
	{"google", []string{"google", "googleapis.com"}},
	{"mistral", []string{"mistral", "mistral.ai"}},
	{"cohere", []string{"cohere", "cohere.com"}},
}

// DetectProvider infers the provider from a hostname. It returns "" for unknown hosts.
func DetectProvider(host string) Provider {
	h := canonicalHostName(host)
	if hostMatches(h, "openrouter", "openrouter.ai") {
		return "openrouter"
	}
	if hostMatches(h, "vercel", "gateway.ai.vercel.app", "gateway.ai.vercel.sh") {
		return "vercel"
	}
	if hostMatches(h, "bedrock", "amazonaws.com") || hostHasLabelPrefix(h, "bedrock") ||
		(strings.HasSuffix(h, ".api.aws") && hostHasLabelPrefix(h, "bedrock-mantle")) {
		return "bedrock"
	}
	if hostMatches(h, "aiplatform.googleapis.com") {
		return "google-vertex"
	}
	for _, r := range hostRules {
		if hostMatches(h, r.domains...) {
			return r.provider
		}
	}
	if hostMatches(h, "alibaba", "aliyuncs.com") || hostHasLabelPrefix(h, "dashscope") {
		return "alibaba"
	}
	for _, r := range hostRules2 {
		if hostMatches(h, r.domains...) {
			return r.provider
		}
	}
	if hostMatches(h, "bytedance", "volces.com") || hostHasLabel(h, "bytedance") {
		return "bytedance"
	}
	for _, r := range hostRules3 {
		if hostMatches(h, r.domains...) {
			return r.provider
		}
	}
	return ""
}

func digitRun(s string, start int) int {
	n := 0
	for start+n < len(s) && s[start+n] >= '0' && s[start+n] <= '9' {
		n++
	}
	return n
}

// IsReasoningModel reports whether model is an OpenAI-style reasoning model (o-series, gpt-5..gpt-9).
func IsReasoningModel(model string) bool {
	name := modelLeafName(model)
	if strings.HasPrefix(name, "o") {
		if n := digitRun(name, 1); n > 0 && ModelMatchesFamily(name, name[:1+n]) {
			return true
		}
	}
	if strings.HasPrefix(name, "gpt-") && len(name) > 4 && name[4] >= '5' && name[4] <= '9' &&
		ModelMatchesFamily(name, name[:5]) {
		return true
	}
	return false
}

// CanHostOpenAIModels reports whether the provider can route to OpenAI models.
func CanHostOpenAIModels(p Provider) bool {
	return p == "openai" || p == "azure" || p == "openrouter" || p == "vercel"
}

// IsGatewayProvider reports whether the provider proxies to other providers.
func IsGatewayProvider(p Provider) bool { return p == "openrouter" || p == "vercel" }

// DetectGatewaySubProvider extracts the underlying provider from a gateway model
// prefix, e.g. "anthropic/claude-sonnet-5" -> "anthropic".
func DetectGatewaySubProvider(model string) Provider {
	slash := strings.IndexByte(model, '/')
	if slash < 1 {
		return ""
	}
	switch strings.ToLower(strings.TrimFunc(model[:slash], isJSSpace)) {
	case "openai":
		return "openai"
	case "anthropic":
		return "anthropic"
	case "google", "vertex", "google-vertex":
		return "google"
	case "mistral", "mistralai":
		return "mistral"
	case "deepseek":
		return "deepseek"
	case "zai", "z-ai":
		return "zai"
	case "moonshotai":
		return "moonshotai"
	case "cohere":
		return "cohere"
	case "xai", "x-ai":
		return "xai"
	}
	return ""
}

func indexOf(parts []string, s string) int {
	for i, p := range parts {
		if p == s {
			return i
		}
	}
	return -1
}

// DetectBedrockModelFamily returns the vendor family of a Bedrock model id ("" if unknown).
func DetectBedrockModelFamily(model string) string {
	parts := strings.Split(modelLeafName(model), ".")
	for _, f := range []string{"anthropic", "meta", "amazon", "mistral", "cohere", "ai21"} {
		if indexOf(parts, f) >= 0 {
			return f
		}
	}
	return ""
}

func isBedrockErgoModel(model string) bool {
	return oneOf(modelLeafName(model), "amazon.ergo-1.0", "us.amazon.ergo-1.0", "global.amazon.ergo-1.0")
}

// BedrockSupportsCaching reports whether a Bedrock model supports explicit prompt caching.
func BedrockSupportsCaching(model string) bool {
	switch DetectBedrockModelFamily(model) {
	case "anthropic":
		return true
	case "amazon":
		parts := strings.Split(modelLeafName(model), ".")
		i := indexOf(parts, "amazon")
		if i < 0 || i+1 >= len(parts) {
			return false
		}
		name := parts[i+1]
		if isBedrockErgoModel(model) {
			return true
		}
		return ModelMatchesFamily(name, "nova") &&
			!ModelMatchesFamily(name, "nova-2-sonic") &&
			!ModelMatchesFamily(name, "nova-2-5-sonic")
	}
	return false
}

func isDigits(s string) bool {
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}

// isJevModel matches ~?typesafe/jev-(<version>[-YYYYMMDD]|latest).
func isJevModel(model string) bool {
	m := strings.TrimPrefix(model, "~")
	v, ok := strings.CutPrefix(m, "typesafe/jev-")
	if !ok {
		return false
	}
	if v == "latest" {
		return true
	}
	ver, date, hasDate := strings.Cut(v, "-")
	if hasDate && !(len(date) == 8 && isDigits(date)) {
		return false
	}
	for _, p := range strings.Split(ver, ".") {
		if !isDigits(p) {
			return false
		}
	}
	return true
}
