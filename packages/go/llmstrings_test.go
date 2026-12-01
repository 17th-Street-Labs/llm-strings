package llmstrings

import (
	"encoding/json"
	"fmt"
	"os"
	"reflect"
	"strings"
	"testing"
)

type fixture struct {
	Input          string          `json:"input"`
	Error          string          `json:"error"`
	Parse          json.RawMessage `json:"parse"`
	Normalize      json.RawMessage `json:"normalize"`
	Validate       json.RawMessage `json:"validate"`
	ValidateStrict json.RawMessage `json:"validateStrict"`
}

func toAny(t *testing.T, v any) any {
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	var out any
	if err := json.Unmarshal(b, &out); err != nil {
		t.Fatal(err)
	}
	return out
}

func rawAny(raw json.RawMessage) any {
	var out any
	_ = json.Unmarshal(raw, &out)
	return out
}

func paramKeysOf(raw json.RawMessage) []string {
	var top map[string]json.RawMessage
	_ = json.Unmarshal(raw, &top)
	if p, ok := top["params"]; ok {
		k, _ := orderedObject(p)
		return k
	}
	if c, ok := top["config"]; ok {
		return paramKeysOf(c)
	}
	return nil
}

func TestConformanceFixtures(t *testing.T) {
	data, err := os.ReadFile("../spec/fixtures.json")
	if err != nil {
		t.Fatalf("fixtures not found (run from the monorepo checkout): %v", err)
	}
	var cases []fixture
	if err := json.Unmarshal(data, &cases); err != nil {
		t.Fatal(err)
	}
	pass, fail := 0, 0
	for _, c := range cases {
		var errs []string
		if c.Error != "" {
			if _, err := Parse(c.Input); err == nil {
				errs = append(errs, "expected parse error")
			}
		} else {
			cfg, err := Parse(c.Input)
			if err != nil {
				t.Fatalf("%s: %v", c.Input, err)
			}
			if got := toAny(t, cfg); !reflect.DeepEqual(got, rawAny(c.Parse)) ||
				!reflect.DeepEqual(cfg.Params.Keys(), orNil(paramKeysOf(c.Parse))) {
				errs = append(errs, fmt.Sprintf("parse: %v != %s", got, c.Parse))
			}
			n := Normalize(cfg, NormalizeOptions{Verbose: true})
			var prov, subProv any
			if n.Provider != "" {
				prov = string(n.Provider)
			}
			if n.SubProvider != "" {
				subProv = string(n.SubProvider)
			}
			got := map[string]any{
				"config": toAny(t, n.Config), "provider": prov, "subProvider": subProv, "changes": toAny(t, n.Changes),
			}
			if !reflect.DeepEqual(got, rawAny(c.Normalize)) ||
				!reflect.DeepEqual(n.Config.Params.Keys(), orNil(paramKeysOf(c.Normalize))) {
				errs = append(errs, fmt.Sprintf("normalize: %v != %s", got, c.Normalize))
			}
			for _, v := range []struct {
				name   string
				strict bool
				want   json.RawMessage
			}{{"validate", false, c.Validate}, {"validateStrict", true, c.ValidateStrict}} {
				issues, err := Validate(c.Input, ValidateOptions{Strict: v.strict})
				if err != nil || !reflect.DeepEqual(toAny(t, issues), rawAny(v.want)) {
					errs = append(errs, fmt.Sprintf("%s: %v (%v) != %s", v.name, toAny(t, issues), err, v.want))
				}
			}
		}
		if len(errs) == 0 {
			pass++
		} else {
			fail++
			if fail <= 10 {
				t.Errorf("FAIL %s\n  %s", c.Input, strings.Join(errs, "\n  "))
			}
		}
	}
	t.Logf("fixtures: %d passed, %d failed of %d", pass, fail, len(cases))
	if fail != 0 || pass != len(cases) {
		t.Fatalf("%d fixtures failed", fail)
	}
}

func orNil(s []string) []string {
	if len(s) == 0 {
		return nil
	}
	return s
}

func TestRoundTripBuild(t *testing.T) {
	cfg, err := Parse("llm://app:sk-1@openai/gpt-6-astra?temp=0.7&stop=a+b")
	if err != nil {
		t.Fatal(err)
	}
	if v, _ := cfg.Params.Get("stop"); cfg.Label != "app" || v != "a b" {
		t.Fatalf("unexpected parse: %+v", cfg)
	}
	if got, want := Build(cfg), "llm://app:sk-1@api.openai.com/gpt-6-astra?temp=0.7&stop=a+b"; got != want {
		t.Fatalf("got %s want %s", got, want)
	}
	_, err = Parse("http://x/y")
	if err == nil || err.Error() != "Invalid scheme: expected \"llm://\", got \"http://\"" {
		t.Fatalf("unexpected error: %v", err)
	}
}
