module LlmStrings
  # Host alias resolution ("openai" -> "api.openai.com").
  module HostAlias
    ALIASES = DATA["hostAliases"]
    Resolution = Struct.new(:host, :alias)

    module_function

    # Honours LLM_STRINGS_<ALIAS>_HOST / LLM_STRINGS_HOST_<ALIAS> overrides.
    def resolve(host, env = ENV)
      key = host.downcase
      return Resolution.new(host, nil) unless ALIASES.key?(key)
      upper = key.upcase
      override = env["LLM_STRINGS_#{upper}_HOST"]
      override = env["LLM_STRINGS_HOST_#{upper}"] if override.nil?
      value = override && !Js.trim(override).empty? ? override : ALIASES[key]
      Resolution.new(Url.normalize_host_value(value), key)
    end
  end
end
