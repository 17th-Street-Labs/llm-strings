module LlmStrings
  # Provider knowledge: params, specs, host/model detection.
  module Providers
    DEFINITIONS = DATA["providerDefinitions"]
    ALIASES = DATA["paramAliases"]
    PROVIDER_PARAMS = DEFINITIONS.each_with_object({}) { |(p, d), h| h[p] = d["params"] }
    PARAM_SPECS = DEFINITIONS.each_with_object({}) { |(p, d), h| h[p] = d["specs"] }
    CACHE_VALUES = DEFINITIONS.each_with_object({}) { |(p, d), h| h[p] = d["cacheValue"] if d.key?("cacheValue") }
    CACHE_TTLS = DEFINITIONS.each_with_object({}) { |(p, d), h| h[p] = d["cacheTtls"] if d.key?("cacheTtls") }
    REASONING_MODEL_UNSUPPORTED = DATA["reasoningModelUnsupported"]

    HOST_ALIAS_PROVIDERS = {
      "aistudio" => "google",
      "vertex" => "google-vertex",
      "grok" => "xai",
      "bfl" => "black-forest-labs",
      "moonshot" => "moonshotai",
      "alibaba" => "alibaba",
      "alibabacloud" => "alibaba",
      "dashscope" => "alibaba",
      "togetherai" => "together",
      "fireworksai" => "fireworks"
    }.freeze

    GATEWAY_PREFIXES = {
      "openai" => "openai", "anthropic" => "anthropic", "google" => "google",
      "vertex" => "google", "google-vertex" => "google", "mistral" => "mistral",
      "mistralai" => "mistral", "deepseek" => "deepseek", "zai" => "zai",
      "z-ai" => "zai", "moonshotai" => "moonshotai", "cohere" => "cohere",
      "xai" => "xai", "x-ai" => "xai"
    }.freeze

    BEDROCK_FAMILIES = %w[anthropic meta amazon mistral cohere ai21].freeze

    # [provider, domains] in the same order as the TypeScript detectProvider().
    TABLE1 = [
      ["minimax", %w[minimax api.minimax.io]],
      ["cloudflare", %w[cloudflare api.cloudflare.com]],
      ["xai", %w[xai x.ai api.x.ai]], ["meta", %w[meta meta.ai api.meta.ai]],
      ["groq", %w[groq groq.com api.groq.com]], ["fal", %w[fal fal.run fal.ai]],
      ["deepinfra", %w[deepinfra deepinfra.com]],
      ["black-forest-labs", %w[bfl bfl.ai api.bfl.ai]],
      ["together", %w[together together.xyz]], ["fireworks", %w[fireworks fireworks.ai]],
      ["deepseek", %w[deepseek deepseek.com]], ["zai", %w[zai z.ai]],
      ["moonshotai", %w[moonshot moonshot.ai]], ["perplexity", %w[perplexity perplexity.ai]]
    ].freeze
    TABLE2 = [
      ["cerebras", %w[cerebras cerebras.ai]], ["replicate", %w[replicate replicate.com]],
      ["prodia", %w[prodia prodia.com]], ["luma", %w[luma lumalabs.ai]]
    ].freeze
    TABLE3 = [
      ["kling", %w[kling klingai.com]], ["elevenlabs", %w[elevenlabs elevenlabs.io]],
      ["assemblyai", %w[assemblyai assemblyai.com]], ["deepgram", %w[deepgram deepgram.com]],
      ["gladia", %w[gladia gladia.io]], ["lmnt", %w[lmnt lmnt.com]],
      ["hume", %w[hume hume.ai]], ["revai", %w[revai rev.ai]],
      ["baseten", %w[baseten baseten.co]], ["huggingface", %w[huggingface huggingface.co]],
      ["azure", %w[azure azure.com]], ["openai", %w[openai openai.com]],
      ["anthropic", %w[anthropic anthropic.com claude.ai]],
      ["google", %w[google googleapis.com]], ["mistral", %w[mistral mistral.ai]],
      ["cohere", %w[cohere cohere.com]]
    ].freeze

    JEV_RE = %r{\A~?typesafe/jev-(?:[0-9]+(?:\.[0-9]+)*(?:-[0-9]{8})?|latest)\z}.freeze

    module_function

    def provider_from_host_alias(alias_name)
      a = alias_name.downcase
      return a if PROVIDER_PARAMS.key?(a)
      HOST_ALIAS_PROVIDERS[a]
    end

    def canonical_host_name(host)
      h = Url.normalize_host_value(host).downcase
      i = h.index(":")
      i ? h[0, i] : h
    end

    def host_matches?(host, *domains)
      domains.any? do |d|
        d = d.downcase
        host == d || host.end_with?(".#{d}")
      end
    end

    def host_has_label?(host, *labels)
      parts = host.split(".", -1)
      labels.any? { |l| parts.include?(l.downcase) }
    end

    def host_has_label_prefix?(host, *prefixes)
      parts = host.split(".", -1)
      prefixes.any? { |p| parts.any? { |part| part.start_with?(p.downcase) } }
    end

    def normalize_model(model)
      Js.trim(model).downcase
    end

    def model_leaf(model)
      n = normalize_model(model)
      slash = n.rindex("/")
      slash ? n[(slash + 1)..-1] : n
    end

    def model_matches_family?(model, family)
      name = model_leaf(model)
      fam = normalize_model(family)
      return false if name.empty? || fam.empty?
      return true if name == fam
      return false unless name.start_with?(fam) && name.length > fam.length
      ["-", "."].include?(name[fam.length])
    end

    def detect_provider(host)
      host = canonical_host_name(host)
      return "openrouter" if host_matches?(host, "openrouter", "openrouter.ai")
      return "vercel" if host_matches?(host, "vercel", "gateway.ai.vercel.app", "gateway.ai.vercel.sh")
      if host_matches?(host, "bedrock", "amazonaws.com") ||
         host_has_label_prefix?(host, "bedrock") ||
         (host.end_with?(".api.aws") && host_has_label_prefix?(host, "bedrock-mantle"))
        return "bedrock"
      end
      return "google-vertex" if host_matches?(host, "aiplatform.googleapis.com")
      TABLE1.each { |p, d| return p if host_matches?(host, *d) }
      return "alibaba" if host_matches?(host, "alibaba", "aliyuncs.com") || host_has_label_prefix?(host, "dashscope")
      TABLE2.each { |p, d| return p if host_matches?(host, *d) }
      return "bytedance" if host_matches?(host, "bytedance", "volces.com") || host_has_label?(host, "bytedance")
      TABLE3.each { |p, d| return p if host_matches?(host, *d) }
      nil
    end

    def reasoning_model?(model)
      name = model_leaf(model)
      o = name[/\Ao[0-9]+/]
      g = name[/\Agpt-[5-9]/]
      (!o.nil? && model_matches_family?(name, o)) || (!g.nil? && model_matches_family?(name, g))
    end

    def can_host_openai_models?(provider)
      %w[openai azure openrouter vercel].include?(provider)
    end

    def gateway_provider?(provider)
      %w[openrouter vercel].include?(provider)
    end

    def detect_gateway_sub_provider(model)
      slash = model.index("/")
      return nil if slash.nil? || slash < 1
      GATEWAY_PREFIXES[normalize_model(model[0, slash])]
    end

    def detect_bedrock_model_family(model)
      parts = model_leaf(model).split(".", -1)
      BEDROCK_FAMILIES.find { |f| parts.include?(f) }
    end

    def bedrock_ergo_model?(model)
      %w[amazon.ergo-1.0 us.amazon.ergo-1.0 global.amazon.ergo-1.0].include?(model_leaf(model))
    end

    def bedrock_supports_caching?(model)
      family = detect_bedrock_model_family(model)
      return true if family == "anthropic"
      if family == "amazon"
        parts = model_leaf(model).split(".", -1)
        idx = parts.index("amazon")
        name = idx ? parts[idx + 1] : nil
        return true if bedrock_ergo_model?(model)
        return false unless name
        return model_matches_family?(name, "nova") &&
          !model_matches_family?(name, "nova-2-sonic") &&
          !model_matches_family?(name, "nova-2-5-sonic")
      end
      false
    end

    def jev_model?(model)
      JEV_RE.match?(model)
    end
  end
end
