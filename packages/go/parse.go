// Package llmstrings parses, builds, normalizes and validates LLM connection
// strings of the form llm://[label[:apiKey]@]host/model[?params].
package llmstrings

import (
	"encoding/json"
	"fmt"
	"strings"
)

// InvalidSchemeError is returned when the connection string's scheme is not "llm".
type InvalidSchemeError struct{ Scheme string }

func (e *InvalidSchemeError) Error() string {
	return fmt.Sprintf("Invalid scheme: expected \"llm://\", got \"%s://\"", e.Scheme)
}

// InvalidURLError is returned when the input is not a parseable URL.
type InvalidURLError struct{ Input string }

func (e *InvalidURLError) Error() string { return "Invalid URL: " + e.Input }

// Params is an insertion-ordered string map. Setting an existing key keeps its position.
type Params struct {
	keys []string
	vals map[string]string
}

// NewParams returns an empty Params.
func NewParams() *Params { return &Params{vals: map[string]string{}} }

// Get returns the value for key.
func (p *Params) Get(key string) (string, bool) {
	if p == nil {
		return "", false
	}
	v, ok := p.vals[key]
	return v, ok
}

// Set stores a value, appending the key if it is new.
func (p *Params) Set(key, value string) {
	if p.vals == nil {
		p.vals = map[string]string{}
	}
	if _, ok := p.vals[key]; !ok {
		p.keys = append(p.keys, key)
	}
	p.vals[key] = value
}

// Keys returns the keys in order.
func (p *Params) Keys() []string {
	if p == nil {
		return nil
	}
	return append([]string(nil), p.keys...)
}

// Len returns the number of params.
func (p *Params) Len() int {
	if p == nil {
		return 0
	}
	return len(p.keys)
}

// MarshalJSON encodes the params as an object in key order.
func (p Params) MarshalJSON() ([]byte, error) {
	var b strings.Builder
	b.WriteByte('{')
	for i, k := range p.keys {
		if i > 0 {
			b.WriteByte(',')
		}
		kb, _ := json.Marshal(k)
		vb, _ := json.Marshal(p.vals[k])
		b.Write(kb)
		b.WriteByte(':')
		b.Write(vb)
	}
	b.WriteByte('}')
	return []byte(b.String()), nil
}

// Config is a parsed LLM connection string.
type Config struct {
	Raw       string `json:"raw"`
	Host      string `json:"host"`
	HostAlias string `json:"hostAlias,omitempty"`
	Model     string `json:"model"`
	Label     string `json:"label,omitempty"`
	APIKey    string `json:"apiKey,omitempty"`
	Params    Params `json:"params"`
}

func pctEncode(s, extra string) string {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c < 0x20 || c > 0x7e || strings.IndexByte(extra, c) >= 0 {
			fmt.Fprintf(&b, "%%%02X", c)
		} else {
			b.WriteByte(c)
		}
	}
	return b.String()
}

func unhex(c byte) int {
	switch {
	case c >= '0' && c <= '9':
		return int(c - '0')
	case c >= 'a' && c <= 'f':
		return int(c-'a') + 10
	case c >= 'A' && c <= 'F':
		return int(c-'A') + 10
	}
	return -1
}

// formDecode decodes application/x-www-form-urlencoded text.
func formDecode(s string) string {
	out := make([]byte, 0, len(s))
	for i := 0; i < len(s); i++ {
		switch {
		case s[i] == '+':
			out = append(out, ' ')
		case s[i] == '%' && i+2 < len(s) && unhex(s[i+1]) >= 0 && unhex(s[i+2]) >= 0:
			out = append(out, byte(unhex(s[i+1])<<4|unhex(s[i+2])))
			i += 2
		default:
			out = append(out, s[i])
		}
	}
	return strings.ToValidUTF8(string(out), "\ufffd")
}

func formEncode(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case c == '*' || c == '-' || c == '.' || c == '_',
			c >= '0' && c <= '9', c >= 'a' && c <= 'z', c >= 'A' && c <= 'Z':
			b.WriteByte(c)
		case c == ' ':
			b.WriteByte('+')
		default:
			fmt.Fprintf(&b, "%%%02X", c)
		}
	}
	return b.String()
}

// Parse parses llm://[label[:apiKey]@]host/model[?key=value&...].
// Params keep query order; a repeated key keeps its first position with the last value.
func Parse(connectionString string) (*Config, error) {
	input := strings.TrimFunc(connectionString, func(r rune) bool { return r <= ' ' })
	colon := strings.IndexByte(input, ':')
	if colon < 0 {
		return nil, &InvalidURLError{connectionString}
	}
	scheme := input[:colon]
	valid := scheme != "" && (scheme[0]|0x20 >= 'a' && scheme[0]|0x20 <= 'z')
	for i := 0; valid && i < len(scheme); i++ {
		c := scheme[i]
		valid = c|0x20 >= 'a' && c|0x20 <= 'z' || c >= '0' && c <= '9' || c == '+' || c == '-' || c == '.'
	}
	if !valid {
		return nil, &InvalidURLError{connectionString}
	}
	scheme = strings.ToLower(scheme)
	if scheme != "llm" {
		return nil, &InvalidSchemeError{scheme}
	}
	rest, _, _ := strings.Cut(input[colon+1:], "#")
	beforeQuery, query, _ := strings.Cut(rest, "?")
	authority, path := "", beforeQuery
	if r, ok := strings.CutPrefix(beforeQuery, "//"); ok {
		if i := strings.IndexByte(r, '/'); i >= 0 {
			authority, path = r[:i], r[i:]
		} else {
			authority, path = r, ""
		}
	}
	userinfo, hostport, hasUser := "", authority, false
	if i := strings.LastIndexByte(authority, '@'); i >= 0 {
		userinfo, hostport, hasUser = authority[:i], authority[i+1:], true
	}
	const userSet = " \"<>`#?{}/:;=@[\\]^|"
	var username, password string
	if hasUser {
		if n, p, ok := strings.Cut(userinfo, ":"); ok {
			username, password = pctEncode(n, userSet), pctEncode(p, userSet)
		} else {
			username = pctEncode(userinfo, userSet)
		}
	}
	urlHost := strings.TrimSuffix(pctEncode(hostport, ""), ":")
	host, alias := ResolveHostAlias(urlHost)
	pathname := pctEncode(path, " \"<>`{}")

	cfg := &Config{
		Raw:       connectionString,
		Host:      host,
		HostAlias: alias,
		Model:     strings.TrimPrefix(pathname, "/"),
		Label:     username,
		APIKey:    password,
		Params:    *NewParams(),
	}
	for _, pair := range strings.Split(query, "&") {
		if pair == "" {
			continue
		}
		k, v, _ := strings.Cut(pair, "=")
		cfg.Params.Set(formDecode(k), formDecode(v))
	}
	return cfg, nil
}

// Build assembles a connection string from a config (Raw is ignored).
func Build(c *Config) string {
	host, _ := ResolveHostAlias(c.Host)
	auth := ""
	if c.Label != "" || c.APIKey != "" {
		auth = c.Label
		if c.APIKey != "" {
			auth += ":" + c.APIKey
		}
		auth += "@"
	}
	var q []string
	for _, k := range c.Params.keys {
		q = append(q, formEncode(k)+"="+formEncode(c.Params.vals[k]))
	}
	qs := ""
	if len(q) > 0 {
		qs = "?" + strings.Join(q, "&")
	}
	return "llm://" + auth + host + "/" + c.Model + qs
}
