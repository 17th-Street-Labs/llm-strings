module LlmStrings
  ValidationIssue = Struct.new(:param, :value, :message, :severity)

  # Validates connection strings against provider specs.
  module Validate
    P = Providers
    JEV_BLOCKED = %w[temperature top_p max_tokens max_completion_tokens reasoning_effort stream].freeze
    KIMI_FIXED = {
      "temperature" => 1, "top_p" => 0.95, "n" => 1, "presence_penalty" => 0, "frequency_penalty" => 0
    }.freeze

    module_function

    # Returns [ok, value] for a strict JSON.parse.
    def try_json(value)
      [true, Js.json_parse(value)]
    rescue Js::JsonError, StandardError
      [false, nil]
    end

    def fam?(model, *families)
      families.any? { |f| P.model_matches_family?(model, f) }
    end

    def validate(connection_string, strict: false)
      parsed = Parse.parse(connection_string)
      result = Normalize.normalize(parsed)
      config = result.config
      provider = result.provider
      sub_provider = result.sub_provider
      model = config.model
      params = config.params
      issues = []
      add = lambda do |param, value, message, severity = "error"|
        issues << ValidationIssue.new(param, value, message, severity)
      end

      unless provider
        add.call("host", config.host, "Unknown provider for host \"#{config.host}\". Validation skipped.",
                 strict ? "error" : "warning")
        return issues
      end

      effective = sub_provider || provider
      specs = P::PARAM_SPECS[effective]
      if provider == "openrouter" && P.jev_model?(model)
        params.each do |key, value|
          next unless JEV_BLOCKED.include?(key)
          add.call(key, value, "Jev uses the Decisions API and does not support chat generation parameter \"#{key}\".")
        end
      end

      gateway_reverse = nil
      if sub_provider
        gateway_reverse = {}
        P::PROVIDER_PARAMS[provider].each { |canonical, specific| gateway_reverse[specific] = canonical }
      end

      known =
        if sub_provider
          sub_canon = P::PROVIDER_PARAMS[sub_provider].keys
          P::PROVIDER_PARAMS[provider].select { |c, _| sub_canon.include?(c) }.values
        else
          P::PROVIDER_PARAMS[provider].values
        end

      leaf = (model.split("/", -1).last || "").split(":", -1).first || ""
      is_astra63 = effective == "openai" && P.model_matches_family?(leaf, "gpt-6.3-astra")
      is_minimax_adaptive = provider == "minimax" && fam?(model, "minimax-m4", "minimax-m3.1-flash")
      is_glm53 = effective == "zai" && leaf == "glm-5.3"
      is_kimi_k3 = effective == "moonshotai" && P.model_matches_family?(model, "kimi-k3")
      effort_value = lambda do
        params.key?("effort") ? params["effort"] : params["reasoning_effort"]
      end

      is_gemini4 = %w[google google-vertex].include?(effective) &&
        fam?(model, "gemini-4-argon", "gemini-4-carbon", "gemini-4-neon", "gemini-4-hydrogen")
      gemini_xhigh = fam?(model, "gemini-4-neon", "gemini-4-hydrogen")
      is_claude52 = effective == "anthropic" &&
        fam?(model, "claude-fable-5-2", "claude-fable-5.2", "claude-mythos-5-2", "claude-mythos-5.2")

      params.each do |key, value|
        if provider == "meta" && key == "reasoning_effort"
          full_effort = %w[muse-wonder-1.0 muse-ember-1.0 muse-ember-1.1 muse-spark-1.3].include?(model)
          limited_effort = %w[muse-spark-1.1 muse-spark-1.2 muse-spark-1.2-contributor muse-spark-1.3-contributor].include?(model)
          if (full_effort && value == "none") || (limited_effort && %w[none max].include?(value))
            add.call(key, value, "Reasoning effort \"#{value}\" is not supported by #{model}.")
            next
          end
        end

        if provider == "cloudflare" && key == "reasoning_effort" && value == "auto" &&
           %w[@cf/deepseek-ai/deepseek-v4.1-flash-1017 @cf/thinkingmachines/inkling-2-small].include?(model)
          next
        end

        sub_spec = nil
        if sub_provider
          canonical = gateway_reverse.fetch(key, key)
          sub_key = P::PROVIDER_PARAMS[sub_provider][canonical]
          sub_spec = sub_key ? P::PARAM_SPECS[sub_provider][sub_key] : nil
        end
        gateway_own_spec = sub_provider && !sub_spec ? P::PARAM_SPECS[provider][key] : nil

        if effective == "openai" && (is_astra63 || fam?(model, "gpt-6-astra", "gpt-6.1-sol", "gpt-6.2-astra", "gpt-6.2-sol")) &&
           key == "reasoning_effort" && !%w[low medium high xhigh max].include?(value)
          add.call(key, value,
                   "\"#{key}\" must be one of [low, medium, high, xhigh, max] for #{model}, got \"#{value}\".")
          next
        end

        next if is_astra63 && provider == "openai" && key == "service_tier" && value == "fast"

        if is_astra63 &&
           ((%w[max_tokens max_completion_tokens max_output_tokens].include?(key) && Js.number(value) > 128_000) ||
            (provider == "openai" && key == "service_tier" && value == "ultrafast"))
          add.call(key, value, "Unsupported \"#{key}\" for GPT-6.3 Astra.")
          next
        end

        if is_minimax_adaptive
          invalid = (key == "reasoning_effort" && %w[none minimal].include?(value)) ||
                    (key == "reasoning_split" && %w[false 0].include?(value))
          if key == "thinking"
            _, setting = try_json(value)
            invalid = !setting.is_a?(Hash) || setting["type"] != "adaptive"
          end
          if invalid
            add.call(key, value, "Unsupported \"#{key}\" for this MiniMax model.")
            next
          end
        end

        if effective == "openai" && P.model_matches_family?(model, "gpt-6.1-terra") && key == "reasoning_effort" && value == "minimal"
          add.call(key, value, 'GPT-6.1 Terra does not support "minimal" reasoning effort.')
          next
        end

        if is_gemini4
          if %w[thinkingLevel reasoning_effort thinking_level effort].include?(key)
            unless %w[low medium high].include?(value) || (gemini_xhigh && value == "xhigh")
              levels = gemini_xhigh ? "low, medium, high, or xhigh" : "low, medium, or high"
              add.call(key, value, "Gemini 4 thinking level must be #{levels} for this model.")
            end
            next
          end
          if %w[thinkingBudget thinking_budget].include?(key) ||
             (%w[maxOutputTokens max_tokens max_completion_tokens].include?(key) && Js.number(value) > 1_048_576) ||
             (gemini_xhigh && (%w[frequencyPenalty frequency_penalty presencePenalty presence_penalty].include?(key) ||
               (%w[candidateCount n].include?(key) && Js.number(value) > 1)))
            add.call(key, value, "Unsupported \"#{key}\" for this Gemini 4 model.")
            next
          end
        end

        if is_claude52
          kind = nil
          if %w[thinking tool_choice].include?(key)
            _, setting = try_json(value)
            kind = setting["type"] if setting.is_a?(Hash)
          end
          if (key == "thinking" && kind != "adaptive") ||
             (key == "tool_choice" && !%w[auto none].include?(kind)) ||
             (key == "temperature" && Js.number(value) != 1) ||
             (key == "top_p" && Js.number(value) != 0.99) || key == "top_k" ||
             (%w[max_tokens max_completion_tokens].include?(key) && Js.number(value) > 128_000)
            add.call(key, value, "Unsupported \"#{key}\" for Claude Fable or Mythos 5.2.")
            next
          end
        end

        if provider == "alibaba" && P.model_matches_family?(model, "qwen4-max") && key == "thinking_budget"
          budget = Js.number(value)
          if params.key?("reasoning_effort") || !budget.finite? || budget != budget.truncate || budget > 262_144
            add.call(key, value, "Qwen4 Max thinking budget must be an integer from 1 to 262144 and cannot be combined with reasoning effort.")
            next
          end
        end

        if is_glm53 || is_kimi_k3
          invalid = false
          if key == "thinking"
            ok, setting = try_json(value)
            invalid = !ok || !(setting.is_a?(Hash) && setting["type"] == "enabled")
          end
          if invalid || (key == "reasoning_effort" && !%w[low high max].include?(value))
            add.call(key, value,
                     "#{is_glm53 ? 'GLM-5.3' : 'Kimi K3'} always thinks; use enabled thinking and low, high, or max effort.")
            next
          end
        end

        if is_kimi_k3
          if (KIMI_FIXED.key?(key) && Js.number(value) != KIMI_FIXED[key]) ||
             (key == "max_completion_tokens" && Js.number(value) > 1_048_576)
            add.call(key, value,
                     "Unsupported \"#{key}\" for Kimi K3; use low/high/max effort, fixed sampling defaults, and at most 1048576 completion tokens.")
            next
          end
        end

        if effective == "anthropic" && fam?(model, "claude-haiku-5-5", "claude-haiku-5.5")
          invalid = false
          if key == "thinking"
            ok, s = try_json(value)
            invalid =
              if !ok || !s.is_a?(Hash)
                true
              else
                !%w[adaptive disabled].include?(s["type"]) ||
                  s.key?("budget_tokens") || s.key?("budgetTokens") ||
                  (s["type"] == "disabled" && %w[xhigh max].include?(effort_value.call))
              end
          end
          if invalid ||
             (key == "temperature" && Js.number(value) != 1) ||
             (key == "top_p" && Js.number(value) != 0.99) ||
             key == "top_k"
            add.call(key, value,
                     "Claude Haiku 5.5 accepts adaptive thinking, or disabled thinking up to high effort; omit sampling parameters (only temperature=1 or top_p=0.99 are accepted).")
            next
          end
        end

        if effective == "google" && P.model_matches_family?(model, "gemini-3.8-flash") &&
           %w[thinkingLevel reasoning_effort].include?(key) && value == "minimal"
          add.call(key, value,
                   "\"#{key}\" does not support \"minimal\" for Gemini 3.8 Flash; use low, medium, or high.")
          next
        end

        if effective == "xai" && P.model_matches_family?(model, "grok-4.7")
          if key == "reasoning_effort" && !%w[low medium high xhigh].include?(value)
            add.call(key, value, "Grok 4.7 reasoning effort must be low, medium, high, or xhigh.")
            next
          end
          if %w[logprobs top_logprobs].include?(key)
            add.call(key, value, "Grok 4.7 ignores \"#{key}\".", strict ? "error" : "warning")
            next
          end
        end

        if effective == "anthropic" && fam?(model, "claude-fable-5-1", "claude-opus-5-5") && key == "thinking"
          ok, thinking = try_json(value)
          unless ok && thinking.is_a?(Hash) && thinking.key?("type") && thinking["type"] == "adaptive"
            add.call(key, value,
                     "This Claude model requires adaptive thinking; use thinking={\"type\":\"adaptive\"} or omit it.")
            next
          end
        end

        if effective == "anthropic" && fam?(model, "claude-sonnet-5-5", "claude-sonnet-5.5")
          if %w[thinking tool_choice].include?(key)
            ok, setting = try_json(value)
            type = ok && setting.is_a?(Hash) && setting.key?("type") ? setting["type"] : nil
            bad =
              if key == "thinking"
                (type != "adaptive" && type != "between_tools") ||
                  (type == "between_tools" && (setting.length != 1 || %w[xhigh max].include?(effort_value.call)))
              else
                type != "auto" && type != "none"
              end
            if bad
              add.call(key, value,
                       if key == "thinking"
                         "Claude Sonnet 5.5 accepts adaptive thinking, or between_tools at low, medium, or high effort."
                       else
                         "Claude Sonnet 5.5 accepts tool_choice types \"auto\" and \"none\"."
                       end)
              next
            end
          end
          if (key == "temperature" && value != "1") || (key == "top_p" && value != "1") || key == "top_k"
            add.call(key, value, "Claude Sonnet 5.5 does not accept a non-default \"#{key}\".")
            next
          end
        end

        if provider == "bedrock"
          family = P.detect_bedrock_model_family(model)
          if key == "topK" && family && !%w[anthropic cohere mistral].include?(family)
            add.call(key, value, "\"topK\" is not supported by #{family} models on Bedrock.")
            next
          end
          if key == "cache_ttl" && P.bedrock_ergo_model?(model)
            add.call(key, value, "Use cache=true for Amazon Ergo. Bedrock sets the cache TTL.")
            next
          end
          if key == "cache_control" && !P.bedrock_supports_caching?(model)
            add.call(key, value,
                     "Explicit prompt caching is not supported for Bedrock #{family || 'unknown'} models.")
            next
          end
        end

        if !known.include?(key) && !specs[key] && !gateway_own_spec
          add.call(key, value, "Unknown param \"#{key}\" for #{effective}.") if strict
          next
        end

        spec = sub_spec || gateway_own_spec || specs[key]
        next unless spec

        if effective == "anthropic" || (provider == "bedrock" && P.detect_bedrock_model_family(model) == "anthropic")
          if %w[temperature top_p topP].include?(key)
            other = key == "temperature" ? (provider == "bedrock" ? "topP" : "top_p") : "temperature"
            if key == "temperature" && params.key?(other)
              add.call(key, value, "Cannot specify both \"temperature\" and \"#{other}\" for Anthropic models.")
            end
          end
        end

        type = spec["type"]
        if type == "number"
          num = Js.number(value)
          if num.nan?
            add.call(key, value, "\"#{key}\" should be a number, got \"#{value}\".")
            next
          end
          if !spec["min"].nil? && num < spec["min"]
            add.call(key, value, "\"#{key}\" must be >= #{Js.fmt_num(spec['min'])}, got #{Js.fmt_num(num)}.")
          end
          if !spec["max"].nil? && num > spec["max"]
            add.call(key, value, "\"#{key}\" must be <= #{Js.fmt_num(spec['max'])}, got #{Js.fmt_num(num)}.")
          end
        end

        if type == "boolean" && !%w[true false 0 1].include?(value)
          add.call(key, value, "\"#{key}\" should be a boolean (true/false), got \"#{value}\".")
        end

        if %w[json string[]].include?(type)
          good = true
          unless type == "string[]" && !Js.trim(value).start_with?("[")
            ok, pj = try_json(value)
            good = ok
            good = pj.is_a?(Array) && pj.all? { |i| i.is_a?(String) } if good && type == "string[]"
          end
          unless good
            add.call(key, value,
                     type == "string[]" ? "\"#{key}\" should be a JSON array of strings." : "\"#{key}\" should be valid JSON.")
          end
        end

        if type == "string" && spec["values"] && !spec["values"].include?(value)
          add.call(key, value, "\"#{key}\" must be one of [#{spec['values'].join(', ')}], got \"#{value}\".")
        end
      end

      issues
    end
  end
end
