package server

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/shurco/firmisto/internal/openapi"
	"github.com/shurco/firmisto/internal/testutil"
)

// undocumented are the routes that GET /v1/openapi.json leaves out: they are for the own web app,
// for the page of a signer or for whoever runs the server. A new route is here or in the
// description, see scripts/openapi.
var undocumented = []string{
	"GET /health",
	"GET /v1/openapi.json",
	"USE /embed",

	// Sign-in and the account of the person.
	"POST /v1/auth/signup",
	"POST /v1/auth/setup",
	"POST /v1/auth/signin",
	"POST /v1/auth/refresh",
	"POST /v1/auth/signout",
	"POST /v1/auth/verify-email",
	"POST /v1/auth/change-email",
	"POST /v1/auth/password/forgot",
	"POST /v1/auth/password/reset",
	"GET /v1/auth/methods",
	"GET /v1/auth/oidc/login",
	"GET /v1/auth/oidc/callback",
	"POST /v1/auth/oidc/exchange",
	"POST /v1/auth/2fa/challenge",
	"POST /v1/auth/2fa/setup",
	"POST /v1/auth/2fa/enable",
	"POST /v1/auth/2fa/disable",
	"POST /v1/auth/2fa/recovery-codes",
	"GET /v1/users/me",
	"PATCH /v1/users/me",
	"POST /v1/users/me/password",
	"POST /v1/users/me/email",
	"GET /v1/users/me/sessions",
	"DELETE /v1/users/me/sessions",
	"DELETE /v1/users/me/sessions/{session_id}",
	"POST /v1/templates/favorites",
	"DELETE /v1/templates/favorites/{template_id}",

	// Organizations, members and invitations.
	"GET /v1/organizations",
	"POST /v1/organizations",
	"POST /v1/organizations/{organization_id}/switch",
	"GET /v1/organizations/{organization_id}",
	"PUT /v1/organizations/{organization_id}",
	"DELETE /v1/organizations/{organization_id}",
	"GET /v1/members",
	"PUT /v1/members/{member_id}",
	"DELETE /v1/members/{member_id}",
	"POST /v1/members/transfer",
	"POST /v1/members/leave",
	"GET /v1/members/invitations",
	"POST /v1/members/invitations",
	"DELETE /v1/members/invitations/{invitation_id}",
	"POST /v1/invitations/preview",
	"POST /v1/invitations/accept",

	// The dashboard and the settings of the organization, without webhooks.
	"GET /v1/stats",
	"GET /v1/events",
	"GET /v1/settings/api",
	"POST /v1/settings/api",
	"PATCH /v1/settings/api/{id}",
	"DELETE /v1/settings/api/{id}",
	"GET /v1/settings/signing-keys",
	"POST /v1/settings/signing-keys/generate",
	"POST /v1/settings/signing-keys/import",
	"POST /v1/settings/signing-keys/{id}/activate",
	"GET /v1/settings/signing-keys/{id}/certificate",
	"GET /v1/settings/embed",
	"PUT /v1/settings/embed",
	"GET /v1/settings/branding",
	"PUT /v1/settings/branding",
	"PUT /v1/settings/branding/logo",
	"DELETE /v1/settings/branding/logo",
	"GET /v1/settings/documents",
	"PUT /v1/settings/documents",
	"GET /v1/settings/email/templates",
	"GET /v1/settings/email/templates/{name}",
	"PUT /v1/settings/email/templates/{name}",
	"DELETE /v1/settings/email/templates/{name}",
	"GET /v1/settings/i18n/locales",

	// The server.
	"GET /v1/server/jobs",
	"POST /v1/server/jobs/{id}/retry",
	"GET /v1/server/status",
	"GET /v1/server/settings",
	"GET /v1/server/settings/registration",
	"PUT /v1/server/settings/registration",
	"GET /v1/server/settings/oidc",
	"PUT /v1/server/settings/oidc",
	"POST /v1/server/settings/oidc/test",
	"PUT /v1/server/settings/email",
	"PUT /v1/server/settings/sms",
	"PUT /v1/server/settings/storage",
	"PUT /v1/server/settings/geolocation",
	"GET /v1/server/settings/tsa",
	"PUT /v1/server/settings/tsa",
	"DELETE /v1/server/settings/geolocation/maxmind-key",
	"POST /v1/server/settings/email/test",
	"POST /v1/server/settings/sms/test",
	"POST /v1/server/settings/storage/test",
	"POST /v1/server/settings/geolocation/download",

	// The page of the signer and what anybody may check.
	"GET /v1/sign/{token}",
	"PUT /v1/sign/{token}/draft",
	"POST /v1/sign/{token}/identify",
	"POST /v1/sign/{token}/open",
	"POST /v1/sign/{token}/complete",
	"POST /v1/sign/{token}/decline",
	"GET /v1/sign/{token}/file",
	"POST /v1/sign/{token}/files",
	"GET /v1/sign/{token}/document",
	"GET /v1/sign/{token}/logo",
	"POST /v1/verify/pdf",
	"GET /v1/verify/documents/{id}",
}

// The description and the app have the same routes.
func TestOpenAPI_CoversRoutes(t *testing.T) {
	var spec struct {
		Paths map[string]map[string]any `json:"paths"`
	}
	if err := json.Unmarshal(openapi.Spec, &spec); err != nil {
		t.Fatalf("openapi.json: %v", err)
	}
	documented := map[string]string{}
	for path, operations := range spec.Paths {
		for method := range operations {
			method = strings.ToUpper(method)
			documented[routeKey(method, path)] = method + " " + path
		}
	}
	left := map[string]string{}
	for _, r := range undocumented {
		method, path, _ := strings.Cut(r, " ")
		left[routeKey(method, path)] = r
	}

	registered := registeredRoutes(newApp(testDeps(t)))
	for key, r := range registered {
		switch {
		case documented[key] == "" && left[key] == "":
			t.Errorf("%s is not in openapi.json: annotate it and run go run ./scripts/openapi, or add it to undocumented", r)
		case documented[key] != "" && left[key] != "":
			t.Errorf("%s is in openapi.json and in undocumented", r)
		}
	}
	for key, r := range documented {
		if registered[key] == "" {
			t.Errorf("openapi.json has %s, but the app has no such route", r)
		}
	}
	for key, r := range left {
		if registered[key] == "" {
			t.Errorf("undocumented has %s, but the app has no such route", r)
		}
	}
}

func TestOpenAPI_NoSignIn(t *testing.T) {
	resp, err := newApp(testDeps(t)).Test(httptest.NewRequest(http.MethodGet, "/v1/openapi.json", nil), testutil.WaitForHandler)
	if err != nil {
		t.Fatalf("app.Test: %v", err)
	}
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("read body: %v", err)
	}
	if resp.StatusCode != http.StatusOK || string(body) != string(openapi.Spec) {
		t.Errorf("status = %d with %d bytes, want 200 with the description", resp.StatusCode, len(body))
	}
	if got := resp.Header.Get("Content-Type"); !strings.HasPrefix(got, "application/json") {
		t.Errorf("Content-Type = %q, want JSON", got)
	}
}
