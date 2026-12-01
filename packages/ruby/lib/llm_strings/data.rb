require "json"

module LlmStrings
  # Shared provider data (copy of packages/spec/data.json).
  DATA = JSON.parse(File.read(File.join(__dir__, "data.json"), encoding: "UTF-8")).freeze
end
