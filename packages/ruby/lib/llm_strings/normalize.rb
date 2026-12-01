module LlmStrings
  NormalizeChange = Struct.new(:from, :to, :value, :reason)
  NormalizeResult = Struct.new(:config, :provider, :sub_provider, :changes)

  # Normalizes params for the target provider.
  module Normalize
    DURATION_RE = /\A[0-9]+[mh]\z/.freeze
    P = Providers

    module_function

    def normalize(config, verbose: false)
      provider = (config.host_alias && P.provider_from_host_alias(config.host_alias)) ||
                 P.detect_provider(config.host)
      sub_provider = provider && P.gateway_provider?(provider) ? P.detect_gateway_sub_provider(config.model) : nil
      changes = []
      params = {}
      model = config.model

      effort = nil
      config.params.each { |k, v| effort = v if P::ALIASES.fetch(k, k) == "effort" }
      supports_no_reasoning = %w[gpt-6-sol gpt-6-luna gpt-6.1-terra].any? { |f| P.model_matches_family?(model, f) }

      config.params.each do |raw_key, value|
        key = raw_key

        if P::ALIASES.key?(key)
          canonical = P::ALIASES[key]
          if verbose
            changes << NormalizeChange.new(key, canonical, value, "alias: \"#{key}\" → \"#{canonical}\"")
          end
          key = canonical
        end

        if key == "cache" && provider
          cache_value = P::CACHE_VALUES[provider]
          cache_value = nil if provider == "bedrock" && !P.bedrock_supports_caching?(model)
          if cache_value.nil? || cache_value.empty?
            if verbose
              changes << NormalizeChange.new(
                "cache", "(dropped)", value,
                "#{provider} does not use a cache param for this model (caching is automatic or unsupported)"
              )
            end
            next
          end
          is_bool = %w[true 1 yes].include?(value)
          is_duration = DURATION_RE.match?(value)
          if is_bool || is_duration
            pk = (P::PROVIDER_PARAMS[provider] || {})["cache"]
            provider_key = pk.nil? || pk.empty? ? "cache" : pk
            if verbose
              changes << NormalizeChange.new(
                "cache", provider_key, cache_value,
                "cache=#{value} → #{provider_key}=#{cache_value} for #{provider}"
              )
            end
            params[provider_key] = cache_value
            if is_duration && !P::CACHE_TTLS[provider].nil?
              if verbose
                changes << NormalizeChange.new(
                  "cache", "cache_ttl", value, "cache=#{value} → cache_ttl=#{value} for #{provider}"
                )
              end
              params["cache_ttl"] = value
            end
            next
          end
        end

        if provider && P::PROVIDER_PARAMS.key?(provider)
          provider_key = P::PROVIDER_PARAMS[provider][key]
          if provider_key && !provider_key.empty? && provider_key != key
            if verbose
              changes << NormalizeChange.new(
                key, provider_key, value, "#{provider} uses \"#{provider_key}\" instead of \"#{key}\""
              )
            end
            key = provider_key
          end
        end

        if provider == "moonshotai" && P.model_matches_family?(model, "kimi-k3") && key == "max_tokens"
          if verbose
            changes << NormalizeChange.new(
              key, "max_completion_tokens", value,
              "Kimi K3 uses max_completion_tokens instead of max_tokens"
            )
          end
          key = "max_completion_tokens"
        end

        reasoning = provider && P.can_host_openai_models?(provider) && P.reasoning_model?(model)

        if reasoning && key == "max_tokens"
          if verbose
            changes << NormalizeChange.new(
              "max_tokens", "max_completion_tokens", value,
              "OpenAI reasoning models use max_completion_tokens instead of max_tokens"
            )
          end
          key = "max_completion_tokens"
        end

        is_gpt6_unsupported =
          %w[gpt-6-astra gpt-6.1-sol gpt-6.2-astra gpt-6.2-sol gpt-6-sol gpt-6-luna gpt-6.1-terra].any? { |f| P.model_matches_family?(model, f) } &&
          %w[top_logprobs logprobs].include?(key)

        if reasoning &&
           !(supports_no_reasoning && effort == "none" &&
             %w[temperature top_p top_logprobs logprobs].include?(key)) &&
           (P::REASONING_MODEL_UNSUPPORTED.include?(key) || is_gpt6_unsupported)
          if verbose
            changes << NormalizeChange.new(
              key, "(dropped)", value,
              "#{provider} reasoning model \"#{model}\" does not support \"#{key}\""
            )
          end
          next
        end

        params[key] = value
      end

      NormalizeResult.new(config.with_params(params), provider, sub_provider, changes)
    end
  end
end
