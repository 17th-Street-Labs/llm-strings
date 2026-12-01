require_relative "lib/llm_strings/version"

Gem::Specification.new do |s|
  s.name        = "llm_strings"
  s.version     = LlmStrings::VERSION
  s.summary     = "Parse, normalize and validate LLM connection strings (llm://...)"
  s.authors     = ["llm-strings contributors"]
  s.homepage    = "https://github.com/17th-Street-Labs/llm-strings"
  s.license     = "MIT"
  s.required_ruby_version = ">= 2.6"
  s.files       = Dir["lib/**/*", "README.md", "LICENSE"]
  s.require_paths = ["lib"]
end
