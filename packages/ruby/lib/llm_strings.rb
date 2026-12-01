require "llm_strings/version"
require "llm_strings/js"
require "llm_strings/url"
require "llm_strings/data"
require "llm_strings/host_alias"
require "llm_strings/providers"
require "llm_strings/parse"
require "llm_strings/normalize"
require "llm_strings/validate"

# Parse, normalize and validate LLM connection strings.
module LlmStrings
  class << self
    def parse(connection_string)
      Parse.parse(connection_string)
    end

    def build(host:, model:, params: {}, label: nil, api_key: nil)
      Parse.build(host: host, model: model, params: params, label: label, api_key: api_key)
    end

    def normalize(config, verbose: false)
      Normalize.normalize(config, verbose: verbose)
    end

    def validate(connection_string, strict: false)
      Validate.validate(connection_string, strict: strict)
    end

    def detect_provider(host)
      Providers.detect_provider(host)
    end

    def resolve_host_alias(host, env = ENV)
      HostAlias.resolve(host, env)
    end
  end
end
