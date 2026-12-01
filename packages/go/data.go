package llmstrings

import (
	_ "embed"
	"encoding/json"
	"strings"
	"sync"
)

//go:embed data/data.json
var dataJSON []byte

type paramSpec struct {
	Type   string
	Min    *float64
	Max    *float64
	Values []string
}

type providerDef struct {
	// paramKeys are canonical names in declaration order; params maps canonical -> provider-specific.
	paramKeys  []string
	params     map[string]string
	specs      map[string]*paramSpec
	cacheValue string
	cacheTTLs  []string
	hasTTLs    bool
}

type specData struct {
	hostAliases          map[string]string
	paramAliases         map[string]string
	providers            map[string]*providerDef
	reasoningUnsupported map[string]bool
}

var (
	dataOnce sync.Once
	spec     *specData
)

// orderedObject decodes a JSON object preserving key order.
func orderedObject(raw json.RawMessage) ([]string, map[string]json.RawMessage) {
	dec := json.NewDecoder(strings.NewReader(string(raw)))
	if _, err := dec.Token(); err != nil {
		panic(err)
	}
	var keys []string
	vals := map[string]json.RawMessage{}
	for dec.More() {
		t, err := dec.Token()
		if err != nil {
			panic(err)
		}
		k := t.(string)
		var v json.RawMessage
		if err := dec.Decode(&v); err != nil {
			panic(err)
		}
		if _, dup := vals[k]; !dup {
			keys = append(keys, k)
		}
		vals[k] = v
	}
	return keys, vals
}

func loadData() *specData {
	dataOnce.Do(func() {
		var top map[string]json.RawMessage
		must(json.Unmarshal(dataJSON, &top))
		d := &specData{
			hostAliases:          map[string]string{},
			paramAliases:         map[string]string{},
			providers:            map[string]*providerDef{},
			reasoningUnsupported: map[string]bool{},
		}
		must(json.Unmarshal(top["hostAliases"], &d.hostAliases))
		must(json.Unmarshal(top["paramAliases"], &d.paramAliases))
		var unsupported []string
		must(json.Unmarshal(top["reasoningModelUnsupported"], &unsupported))
		for _, u := range unsupported {
			d.reasoningUnsupported[u] = true
		}
		_, defs := orderedObject(top["providerDefinitions"])
		for name, raw := range defs {
			var obj map[string]json.RawMessage
			must(json.Unmarshal(raw, &obj))
			def := &providerDef{params: map[string]string{}, specs: map[string]*paramSpec{}}
			def.paramKeys, _ = orderedObject(obj["params"])
			must(json.Unmarshal(obj["params"], &def.params))
			var specs map[string]struct {
				Type   string   `json:"type"`
				Min    *float64 `json:"min"`
				Max    *float64 `json:"max"`
				Values []string `json:"values"`
			}
			must(json.Unmarshal(obj["specs"], &specs))
			for k, s := range specs {
				def.specs[k] = &paramSpec{Type: s.Type, Min: s.Min, Max: s.Max, Values: s.Values}
			}
			if v, ok := obj["cacheValue"]; ok {
				must(json.Unmarshal(v, &def.cacheValue))
			}
			if v, ok := obj["cacheTtls"]; ok {
				def.hasTTLs = true
				must(json.Unmarshal(v, &def.cacheTTLs))
			}
			d.providers[name] = def
		}
		spec = d
	})
	return spec
}

func must(err error) {
	if err != nil {
		panic("llmstrings: bad embedded data: " + err.Error())
	}
}
