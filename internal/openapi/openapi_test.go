package openapi

import (
	"encoding/json"
	"regexp"
	"strings"
	"testing"
)

// No answer has a secret of the server or a password. The one secret that a client may read is
// the one of a webhook, in the answer that creates it and in the one that replaces it.
func TestOpenAPI_NoServerSecrets(t *testing.T) {
	var spec struct {
		Paths map[string]map[string]struct {
			Responses map[string]any `json:"responses"`
		} `json:"paths"`
		Components struct {
			Schemas map[string]any `json:"schemas"`
		} `json:"components"`
	}
	if err := json.Unmarshal(Spec, &spec); err != nil {
		t.Fatalf("openapi.json: %v", err)
	}

	secret := regexp.MustCompile(`(?i)secret|key_hash|password`)
	const webhookSecret = "post /v1/settings/webhooks: secret"
	const rotatedSecret = "post /v1/settings/webhooks/{id}/rotate-secret: secret"
	found := map[string]bool{}

	// walk collects the names of the properties below node, through every $ref.
	var walk func(node any, seen map[string]bool, route string)
	walk = func(node any, seen map[string]bool, route string) {
		switch node := node.(type) {
		case []any:
			for _, item := range node {
				walk(item, seen, route)
			}
		case map[string]any:
			if ref, ok := node["$ref"].(string); ok {
				if name := strings.TrimPrefix(ref, "#/components/schemas/"); !seen[name] {
					seen[name] = true
					walk(spec.Components.Schemas[name], seen, route)
				}
			}
			if properties, ok := node["properties"].(map[string]any); ok {
				for name := range properties {
					if secret.MatchString(name) && name != "secret_set" { // only says that there is one
						found[route+": "+name] = true
					}
				}
			}
			for _, value := range node {
				walk(value, seen, route)
			}
		}
	}
	for path, operations := range spec.Paths {
		for method, operation := range operations {
			walk(operation.Responses, map[string]bool{}, method+" "+path)
		}
	}

	if !found[webhookSecret] {
		t.Errorf("%s is not found: the test does not see into the schemas", webhookSecret)
	}
	delete(found, webhookSecret)
	delete(found, rotatedSecret)
	for where := range found {
		t.Errorf("an answer has a secret: %s", where)
	}
}
