require "minitest/autorun"
require "json"
require "llm_strings"

class TestConformance < Minitest::Test
  HERE = File.expand_path(__dir__)
  CANDIDATES = [ENV["LLM_STRINGS_FIXTURES"], File.join(HERE, "fixtures.json"),
                File.join(HERE, "..", "..", "spec", "fixtures.json")].compact

  def cfg(c)
    d = { "raw" => c.raw, "host" => c.host }
    d["hostAlias"] = c.host_alias unless c.host_alias.nil?
    d["model"] = c.model
    d["label"] = c.label unless c.label.nil?
    d["apiKey"] = c.api_key unless c.api_key.nil?
    d["params"] = c.params
    d
  end

  def issues(list)
    list.map { |i| { "param" => i.param, "value" => i.value, "message" => i.message, "severity" => i.severity } }
  end

  def assert_same_or_nil(expected, actual)
    expected.nil? ? assert_nil(actual) : assert_equal(expected, actual)
  end

  def check(kase)
    s = kase["input"]
    if kase.key?("error")
      assert_raises(ArgumentError) { LlmStrings.parse(s) }
      return
    end
    parsed = LlmStrings.parse(s)
    assert_equal kase["parse"], cfg(parsed)
    n = LlmStrings.normalize(parsed, verbose: true)
    exp = kase["normalize"]
    assert_equal exp["config"], cfg(n.config)
    assert_same_or_nil exp["provider"], n.provider
    assert_same_or_nil exp["subProvider"], n.sub_provider
    assert_equal exp["changes"],
                 n.changes.map { |c| { "from" => c.from, "to" => c.to, "value" => c.value, "reason" => c.reason } }
    assert_equal kase["validate"], issues(LlmStrings.validate(s))
    assert_equal kase["validateStrict"], issues(LlmStrings.validate(s, strict: true))
  end

  def test_all_fixtures
    path = CANDIDATES.find { |p| File.file?(p) }
    skip "fixtures.json not found" unless path
    cases = JSON.parse(File.read(path, encoding: "UTF-8"))
    failures = []
    cases.each do |kase|
      begin
        check(kase)
      rescue Minitest::Assertion => e
        failures << [kase["input"], e.message[0, 300]]
      end
    end
    puts "fixtures: #{cases.length}, failed: #{failures.length}"
    assert_empty failures.first(5)
  end

  def test_build_roundtrip
    s = LlmStrings.build(host: "openai", model: "gpt-4o", params: { "temp" => "0.7", "stop" => "a b" },
                         label: "app", api_key: "k")
    assert_equal "llm://app:k@api.openai.com/gpt-4o?temp=0.7&stop=a+b", s
    c = LlmStrings.parse(s)
    assert_equal ["app", "k", "a b"], [c.label, c.api_key, c.params["stop"]]
  end

  def test_non_llm_scheme
    assert_raises(ArgumentError) { LlmStrings.parse("https://api.openai.com/x") }
  end

  def test_js_semantics
    js = LlmStrings::Js
    assert_equal 16, js.number("0x10")
    assert_equal 0, js.number("")
    assert js.number("1_0").nan?
    assert js.number("nan").nan?
    assert_equal 5, js.number("5.")
    assert_equal "1e+21", js.fmt_num(1e21)
    assert_equal "1e-7", js.fmt_num(1e-7)
    assert_equal "10000000000000000", js.fmt_num(1e16)
    assert_equal "0.5", js.fmt_num(0.5)
    assert_raises(js::JsonError) { js.json_parse("NaN") }
    assert_raises(js::JsonError) { js.json_parse("{} // x") }
    assert_equal({ "a" => [1, nil] }, js.json_parse(' {"a": [1, null]} '))
  end
end
