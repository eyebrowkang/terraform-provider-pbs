package conformance

import (
	"encoding/json"
	"os"
	"strings"
	"testing"
)

// property is a parameter in PBS's API schema.
type property struct {
	Type      string   `json:"type"`
	Optional  int      `json:"optional"`
	Default   any      `json:"default"`
	Minimum   *int64   `json:"minimum"`
	Maximum   *int64   `json:"maximum"`
	MinLength *int     `json:"minLength"`
	MaxLength *int     `json:"maxLength"`
	Pattern   string   `json:"pattern"`
	Enum      []string `json:"enum"`
	Items     *struct {
		Enum []string `json:"enum"`
	} `json:"items"`
}

// parameters is an endpoint's parameters, as apidoc.js writes them: properties, or allOf
// of several objects.
type parameters struct {
	Properties map[string]property `json:"properties"`
	AllOf      []parameters        `json:"allOf"`
}

func (p parameters) flatten() map[string]property {
	out := map[string]property{}
	for name, prop := range p.Properties {
		out[name] = prop
	}
	for _, sub := range p.AllOf {
		for name, prop := range sub.flatten() {
			out[name] = prop
		}
	}
	return out
}

type apiNode struct {
	Path     string    `json:"path"`
	Children []apiNode `json:"children"`
	Info     map[string]struct {
		Parameters parameters `json:"parameters"`
	} `json:"info"`
}

// apiSchema maps "METHOD /path" to the endpoint's parameters.
type apiSchema map[string]map[string]property

// loadAPISchema reads testdata/apidoc.js, PBS's API schema for the version the acceptance
// tests run against (make apidoc copies it from the test image).
func loadAPISchema(t *testing.T) apiSchema {
	t.Helper()
	b, err := os.ReadFile("testdata/apidoc.js")
	if err != nil {
		t.Fatal(err)
	}
	// The file is JavaScript: "var apiSchema = [...];" followed by code.
	s := string(b)
	start := strings.Index(s, "[")
	if start < 0 {
		t.Fatal("testdata/apidoc.js has no apiSchema array")
	}
	var nodes []apiNode
	if err := json.NewDecoder(strings.NewReader(s[start:])).Decode(&nodes); err != nil {
		t.Fatalf("testdata/apidoc.js: %v", err)
	}

	schema := apiSchema{}
	var walk func([]apiNode)
	walk = func(nodes []apiNode) {
		for _, n := range nodes {
			for method, info := range n.Info {
				schema[method+" "+n.Path] = info.Parameters.flatten()
			}
			walk(n.Children)
		}
	}
	walk(nodes)
	return schema
}

func (s apiSchema) endpoint(t *testing.T, name string) map[string]property {
	t.Helper()
	params, ok := s[name]
	if !ok {
		t.Fatalf("PBS's API has no %s", name)
	}
	return params
}
