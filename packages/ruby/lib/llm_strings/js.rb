module LlmStrings
  # Helpers reproducing JavaScript semantics (Number(), JSON.parse, trim, String(number)).
  module Js
    class JsonError < StandardError; end

    WS = "\t\n\v\f\r          " \
         "        　﻿".freeze
    WS_RE = /\A[#{Regexp.escape(WS)}]+|[#{Regexp.escape(WS)}]+\z/.freeze
    DEC_RE = /\A([+-]?)([0-9]*)(?:\.([0-9]*))?(?:[eE]([+-]?[0-9]+))?\z/.freeze
    RADIX_RE = /\A0([xXoObB])([0-9a-zA-Z]+)\z/.freeze
    RADIX = { "x" => 16, "o" => 8, "b" => 2 }.freeze
    NAN = Float::NAN

    module_function

    def trim(s)
      s.gsub(WS_RE, "")
    end

    # JavaScript Number(string); returns NaN when invalid.
    def number(s)
      t = trim(s)
      return 0.0 if t.empty?

      if (m = RADIX_RE.match(t))
        base = RADIX[m[1].downcase]
        begin
          return Integer(m[2], base).to_f
        rescue ArgumentError
          return NAN
        end
      end
      return Float::INFINITY if t == "Infinity" || t == "+Infinity"
      return -Float::INFINITY if t == "-Infinity"

      m = DEC_RE.match(t)
      return NAN unless m
      int = m[2]
      frac = m[3] || ""
      return NAN if int.empty? && frac.empty?
      int = "0" if int.empty?
      frac = "0" if frac.empty?
      Float("#{m[1]}#{int}.#{frac}e#{m[4] || 0}")
    end

    # String(number) as JavaScript prints it.
    def fmt_num(x)
      x = x.to_f
      return "NaN" if x.nan?
      return (x > 0 ? "Infinity" : "-Infinity") if x.infinite?
      return "0" if x == 0

      sign = x < 0 ? "-" : ""
      m = /\A([0-9]+)\.?([0-9]*)(?:e([+-]?[0-9]+))?\z/.match(x.abs.to_s)
      int, frac, e = m[1], m[2], m[3].to_i
      digits = int + frac
      n = int.length + e
      lead = digits[/\A0*/].length
      digits = digits[lead..-1]
      n -= lead
      digits = digits.sub(/0+\z/, "")
      digits = "0" if digits.empty?
      k = digits.length
      out =
        if k <= n && n <= 21
          digits + "0" * (n - k)
        elsif n > 0 && n <= 21
          digits[0, n] + "." + digits[n..-1]
        elsif n > -6 && n <= 0
          "0." + "0" * (-n) + digits
        else
          ex = n - 1
          es = (ex >= 0 ? "+" : "-") + ex.abs.to_s
          k == 1 ? digits + "e" + es : digits[0] + "." + digits[1..-1] + "e" + es
        end
      sign + out
    end

    # Strict JSON.parse (RFC 8259). Raises JsonError. Returns Ruby values (nil for null).
    def json_parse(str)
      p = JsonParser.new(str)
      v = p.parse_value
      p.skip_ws
      raise JsonError, "trailing data" unless p.eof?
      v
    end

    class JsonParser
      def initialize(s)
        @s = s
        @i = 0
        @depth = 0
      end

      def eof?
        @i >= @s.length
      end

      def skip_ws
        @i += 1 while !eof? && " \t\n\r".include?(@s[@i])
      end

      def parse_value
        skip_ws
        raise JsonError, "eof" if eof?
        c = @s[@i]
        case c
        when "{" then parse_object
        when "[" then parse_array
        when '"' then parse_string
        when "t" then literal("true", true)
        when "f" then literal("false", false)
        when "n" then literal("null", nil)
        else parse_number
        end
      end

      def literal(word, value)
        raise JsonError, "bad literal" unless @s[@i, word.length] == word
        @i += word.length
        value
      end

      def parse_number
        m = /\A-?(?:0|[1-9][0-9]*)(\.[0-9]+)?([eE][+-]?[0-9]+)?/.match(@s[@i..-1])
        raise JsonError, "bad number" unless m
        @i += m[0].length
        (m[1] || m[2]) ? Float(m[0]) : Integer(m[0], 10)
      end

      def parse_string
        @i += 1
        out = +""
        loop do
          raise JsonError, "unterminated" if eof?
          c = @s[@i]
          @i += 1
          if c == '"'
            return out
          elsif c == "\\"
            raise JsonError, "unterminated" if eof?
            e = @s[@i]
            @i += 1
            case e
            when '"', "\\", "/" then out << e
            when "b" then out << "\b"
            when "f" then out << "\f"
            when "n" then out << "\n"
            when "r" then out << "\r"
            when "t" then out << "\t"
            when "u"
              hex = @s[@i, 4]
              raise JsonError, "bad escape" unless hex && hex =~ /\A[0-9a-fA-F]{4}\z/
              @i += 4
              out << (hex.hex.between?(0xD800, 0xDFFF) ? "�" : [hex.hex].pack("U"))
            else raise JsonError, "bad escape"
            end
          elsif c.ord < 0x20
            raise JsonError, "control char"
          else
            out << c
          end
        end
      end

      def parse_array
        enter
        @i += 1
        arr = []
        skip_ws
        if @s[@i] == "]"
          @i += 1
          @depth -= 1
          return arr
        end
        loop do
          arr << parse_value
          skip_ws
          c = @s[@i]
          @i += 1
          if c == ","
            next
          elsif c == "]"
            @depth -= 1
            return arr
          else
            raise JsonError, "bad array"
          end
        end
      end

      def parse_object
        enter
        @i += 1
        obj = {}
        skip_ws
        if @s[@i] == "}"
          @i += 1
          @depth -= 1
          return obj
        end
        loop do
          skip_ws
          raise JsonError, "bad key" unless @s[@i] == '"'
          key = parse_string
          skip_ws
          raise JsonError, "bad colon" unless @s[@i] == ":"
          @i += 1
          obj[key] = parse_value
          skip_ws
          c = @s[@i]
          @i += 1
          if c == ","
            next
          elsif c == "}"
            @depth -= 1
            return obj
          else
            raise JsonError, "bad object"
          end
        end
      end

      def enter
        @depth += 1
        raise JsonError, "too deep" if @depth > 512
      end
    end
  end
end
