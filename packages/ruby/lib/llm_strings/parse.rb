module LlmStrings
  LlmConnectionConfig = Struct.new(
    :raw, :host, :host_alias, :model, :label, :api_key, :params,
    keyword_init: true
  ) do
    def with_params(new_params)
      dup.tap { |c| c.params = new_params }
    end
  end

  # Parse and build llm://[label[:apiKey]@]host/model[?params] strings.
  module Parse
    module_function

    # Raises ArgumentError on invalid URLs or non-llm schemes.
    def parse(connection_string)
      begin
        url = Url.parse(connection_string)
      rescue Url::InvalidUrl
        raise ArgumentError, "Invalid URL: #{connection_string.inspect}"
      end
      unless url.scheme == "llm"
        raise ArgumentError, "Invalid scheme: expected \"llm://\", got \"#{url.scheme}://\""
      end
      res = HostAlias.resolve(url.host)
      model = url.pathname.start_with?("/") ? url.pathname[1..-1] : url.pathname
      params = {}
      Url.parse_query(url.query).each { |k, v| params[k] = v }
      LlmConnectionConfig.new(
        raw: connection_string,
        host: res.host,
        host_alias: res.alias,
        model: model,
        label: url.username.empty? ? nil : url.username,
        api_key: url.password.empty? ? nil : url.password,
        params: params
      )
    end

    def build(host:, model:, params: {}, label: nil, api_key: nil)
      resolved = HostAlias.resolve(host).host
      auth = ""
      if (label && !label.empty?) || (api_key && !api_key.empty?)
        auth = "#{label}#{api_key && !api_key.empty? ? ":#{api_key}" : ''}@"
      end
      query = Url.form_urlencode((params || {}).to_a)
      "llm://#{auth}#{resolved}/#{model}#{query.empty? ? '' : "?#{query}"}"
    end
  end
end
