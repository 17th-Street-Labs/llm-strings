module LlmStrings
  # Minimal WHATWG-style URL parsing for non-special schemes such as "llm:".
  module Url
    class InvalidUrl < ArgumentError; end

    Parsed = Struct.new(:scheme, :username, :password, :host, :pathname, :query)

    SCHEME_RE = /\A([A-Za-z][A-Za-z0-9+.\-]*):/.freeze
    USERINFO_ENC = " \"#<>?`{}/:;=@[\\]^|".chars.freeze
    PATH_ENC = " \"#<>?`{}".chars.freeze
    FORBIDDEN_HOST = ["\u0000", "\t", "\n", "\r", " ", "#", "/", ":", "<", ">", "?", "@", "[", "\\", "]", "^", "|"].freeze

    module_function

    def encode(s, special)
      out = +""
      s.each_char do |ch|
        o = ch.ord
        if o < 0x20 || o >= 0x7F || special.include?(ch)
          ch.bytes.each { |b| out << format("%%%02X", b) }
        else
          out << ch
        end
      end
      out
    end

    def parse(text)
      s = text.sub(/\A[\x00-\x20]+/, "").sub(/[\x00-\x20]+\z/, "")
      s = s.delete("\t\n\r")
      m = SCHEME_RE.match(s)
      raise InvalidUrl, "Invalid URL" unless m
      scheme = m[1].downcase
      rest = s[m.end(0)..-1]
      frag = rest.index("#")
      rest = rest[0, frag] if frag
      query = ""
      q = rest.index("?")
      if q
        query = rest[(q + 1)..-1]
        rest = rest[0, q]
      end
      username = password = host = ""
      if rest.start_with?("//")
        rest = rest[2..-1]
        slash = rest.index("/")
        authority, path = slash ? [rest[0, slash], rest[slash..-1]] : [rest, ""]
        at = authority.rindex("@")
        hostport = authority
        if at
          userinfo = authority[0, at]
          hostport = authority[(at + 1)..-1]
          colon = userinfo.index(":")
          if colon
            username = userinfo[0, colon]
            password = userinfo[(colon + 1)..-1]
          else
            username = userinfo
          end
          username = encode(username, USERINFO_ENC)
          password = encode(password, USERINFO_ENC)
        end
        host = parse_host_port(hostport)
        raise InvalidUrl, "Invalid URL" if host.empty? && (at || hostport.include?(":"))
      elsif rest.start_with?("/")
        path = rest
      else
        return Parsed.new(scheme, "", "", "", encode(rest, []), query)
      end
      Parsed.new(scheme, username, password, host, parse_path(path), query)
    end

    def parse_host_port(hostport)
      if hostport.start_with?("[")
        close = hostport.index("]")
        raise InvalidUrl, "Invalid URL" unless close
        hostname = hostport[0, close + 1].downcase
        portpart = hostport[(close + 1)..-1]
        raise InvalidUrl, "Invalid URL" if !portpart.empty? && !portpart.start_with?(":")
        portpart = portpart.empty? ? "" : portpart[1..-1]
      else
        colon = hostport.index(":")
        if colon
          hostname = hostport[0, colon]
          portpart = hostport[(colon + 1)..-1]
        else
          hostname = hostport
          portpart = ""
        end
        hostname.each_char { |ch| raise InvalidUrl, "Invalid URL" if FORBIDDEN_HOST.include?(ch) }
        hostname = encode(hostname, [])
      end
      port = ""
      unless portpart.empty?
        raise InvalidUrl, "Invalid URL" unless portpart =~ /\A[0-9]+\z/ && portpart.to_i <= 65_535
        port = portpart.to_i.to_s
      end
      port.empty? ? hostname : "#{hostname}:#{port}"
    end

    def parse_path(path)
      return "" if path.empty?
      segs = path[1..-1].split("/", -1)
      out = []
      segs.each_with_index do |seg, i|
        last = i == segs.length - 1
        low = seg.downcase
        if ["..", ".%2e", "%2e.", "%2e%2e"].include?(low)
          out.pop
          out << "" if last
        elsif [".", "%2e"].include?(low)
          out << "" if last
        else
          out << encode(seg, PATH_ENC)
        end
      end
      "/" + out.join("/")
    end

    # Equivalent of normalizeHostValue() in the TypeScript reference.
    def normalize_host_value(value)
      trimmed = Js.trim(value)
      return trimmed if trimmed.empty?
      if trimmed.include?("://")
        begin
          return parse(trimmed).host
        rescue InvalidUrl
          nil
        end
      end
      trimmed = trimmed[2..-1] if trimmed.start_with?("//")
      slash = trimmed.index("/")
      slash ? trimmed[0, slash] : trimmed
    end

    def hex?(c)
      (48..57).cover?(c) || (65..70).cover?(c) || (97..102).cover?(c)
    end

    def pct_decode(s)
      raw = s.tr("+", " ").bytes
      out = []
      i = 0
      n = raw.length
      while i < n
        c = raw[i]
        if c == 0x25 && i + 2 < n && hex?(raw[i + 1]) && hex?(raw[i + 2])
          out << raw[(i + 1), 2].pack("c*").hex
          i += 3
        else
          out << c
          i += 1
        end
      end
      out.pack("C*").force_encoding("UTF-8").scrub("�")
    end

    def parse_query(query)
      pairs = []
      query.split("&", -1).each do |part|
        next if part.empty?
        eq = part.index("=")
        name, value = eq ? [part[0, eq], part[(eq + 1)..-1]] : [part, ""]
        pairs << [pct_decode(name), pct_decode(value)]
      end
      pairs
    end

    def form_urlencode(pairs)
      enc = lambda do |s|
        out = +""
        s.to_s.dup.force_encoding("UTF-8").each_byte do |b|
          ch = b.chr
          if ch =~ /[A-Za-z0-9*\-._]/
            out << ch
          elsif ch == " "
            out << "+"
          else
            out << format("%%%02X", b)
          end
        end
        out
      end
      pairs.map { |k, v| "#{enc.call(k)}=#{enc.call(v)}" }.join("&")
    end
  end
end
