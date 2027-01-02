package server

import (
	"os"
	"strings"
	"testing"
)

// freeFeatures has, for every row of docs/FREE_FEATURES.md, the routes that do it.
var freeFeatures = map[string][]string{
	"Documents":                   {"POST /v1/documents", "POST /v1/documents/{}/send"},
	"Users":                       {"POST /v1/members/invitations"},
	"PDF seal, your certificate":  {"POST /v1/documents/{}/seal", "POST /v1/settings/signing-keys/import", "PUT /v1/server/settings/tsa"},
	"PDF check":                   {"POST /v1/verify/pdf"},
	"Signing flow":                {"POST /v1/sign/{}/decline", "POST /v1/documents/{}/remind", "PUT /v1/settings/documents"},
	"Journal":                     {"GET /v1/documents/{}/events"},
	"Brand":                       {"PUT /v1/settings/branding", "PUT /v1/settings/branding/logo"},
	"Roles":                       {"GET /v1/members"},
	"OpenID Connect sign-in":      {"GET /v1/auth/oidc/login", "PUT /v1/server/settings/oidc"},
	"Two-factor authentication":   {"POST /v1/auth/2fa/enable"},
	"API":                         {"POST /v1/settings/api", "POST /v1/documents"},
	"Webhooks":                    {"POST /v1/settings/webhooks", "GET /v1/settings/webhooks/{}/deliveries"},
	"Embedded signing":            {"PUT /v1/settings/embed"},
	"Bulk sending":                {"POST /v1/batches", "POST /v1/batches/{}/start"},
	"Conditional fields":          {"PUT /v1/templates/{}"},
	"Import of fields":            {"POST /v1/templates/from-file"},
	"Export of the whole archive": {"POST /v1/exports"},
	"Organizations":               {"POST /v1/organizations"},
}

// featureTable returns the names in the first column of the table of the document.
func featureTable(t *testing.T) []string {
	t.Helper()
	document, err := os.ReadFile("../../docs/FREE_FEATURES.md")
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for line := range strings.Lines(string(document)) {
		cells := strings.Split(line, "|")
		if len(cells) < 4 {
			continue
		}
		name := strings.TrimSpace(cells[1])
		if name != "Feature" && strings.Trim(name, "-") != "" {
			names = append(names, name)
		}
	}
	return names
}

// Every feature that the document promises is in a server that has no license key and no edition:
// its routes are there from the start. That they work is the matter of their own tests.
func TestCommunity_FreeFeaturesEnabled(t *testing.T) {
	routes := registeredRoutes(newApp(testDeps(t)))

	promised := map[string]bool{}
	for _, name := range featureTable(t) {
		promised[name] = true
		if _, ok := freeFeatures[name]; !ok {
			t.Errorf("docs/FREE_FEATURES.md promises %q, which this test does not know", name)
		}
	}
	for name, needed := range freeFeatures {
		if !promised[name] {
			t.Errorf("docs/FREE_FEATURES.md has no row %q", name)
		}
		for _, route := range needed {
			method, path, _ := strings.Cut(route, " ")
			if _, ok := routes[routeKey(method, path)]; !ok {
				t.Errorf("%s: no route %s", name, route)
			}
		}
	}
}
