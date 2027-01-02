package server

import (
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/shurco/firmisto/internal/files"
	"github.com/shurco/firmisto/internal/testutil"
	"github.com/shurco/firmisto/pkg/storage/redis"
)

// Every limited route, with the counter that it uses: the last request within the limit passes, and
// the next one does not.
func TestRateLimit_Routes(t *testing.T) {
	client, user := "0.0.0.0/32", "user:"+testutil.User1.ID
	limits := []struct {
		counter string
		max     int
		routes  []string // method and path
	}{
		{"signup:" + client, 20, []string{"POST /v1/auth/signup"}},
		{"setup:" + client, 20, []string{"POST /v1/auth/setup"}},
		{"signin:" + client, 20, []string{"POST /v1/auth/signin"}},
		{"challenge:" + client, 20, []string{"POST /v1/auth/2fa/challenge"}},
		{"refresh:" + client, 60, []string{"POST /v1/auth/refresh"}},
		{"link:" + client, 20, []string{"POST /v1/auth/verify-email", "POST /v1/auth/change-email", "POST /v1/auth/password/reset"}},
		{"forgot:" + client, 30, []string{"POST /v1/auth/password/forgot"}},
		{"methods:" + client, 60, []string{"GET /v1/auth/methods"}},
		{"oidc_login:" + client, 20, []string{"GET /v1/auth/oidc/login"}},
		{"oidc_callback:" + client, 20, []string{"GET /v1/auth/oidc/callback"}},
		{"oidc_exchange:" + client, 20, []string{"POST /v1/auth/oidc/exchange"}},
		{"verify:" + client, 10, []string{"POST /v1/verify/pdf"}},
		{"verify_document:" + client, 60, []string{"GET /v1/verify/documents/x"}},
		{"signer:" + client, 60, []string{"GET /v1/sign/x", "GET /embed/x"}},
		{"invitation:" + client, 60, []string{"POST /v1/invitations/preview"}},
		{"own_secret:" + user, 10, []string{
			"POST /v1/auth/2fa/setup", "POST /v1/auth/2fa/enable", "POST /v1/auth/2fa/disable", "POST /v1/auth/2fa/recovery-codes",
			"POST /v1/users/me/password", "POST /v1/users/me/email",
		}},
		{"write:/settings:" + user, 10, []string{"POST /v1/settings/webhooks", "DELETE /v1/settings/api/x", "PUT /v1/settings/branding"}},
		{"write:/server/settings:" + user, 10, []string{"PUT /v1/server/settings/smtp"}},
	}
	for _, prefix := range []string{
		"/invitations/accept", "/files", "/documents", "/templates", "/organizations", "/members",
		"/server/settings", "/server/jobs", "/server/status", "/settings", "/stats", "/events", "/users",
	} {
		limits = append(limits, struct {
			counter string
			max     int
			routes  []string
		}{"api:" + prefix + ":" + user, 100, []string{"GET /v1" + prefix}})
	}

	app := limitApp(t)
	sender := as(t, testutil.User1, "")
	for _, limit := range limits {
		for _, route := range limit.routes {
			method, path, _ := strings.Cut(route, " ")
			if err := redis.Conn.Set("rate:"+limit.counter, limit.max-1, time.Minute); err != nil {
				t.Fatal(err)
			}
			if got := app.send(t, sender, method, path, "{}"); got.status == http.StatusTooManyRequests {
				t.Errorf("%s: 429 before the limit of %d", route, limit.max)
			}
			assertAnswer(t, route+" over the limit", app.send(t, sender, method, path, "{}"), http.StatusTooManyRequests, "rate_limited")
		}
	}
}

// A template with 300 pages has 300 pictures, so their signed addresses use up no limit.
func TestRateLimit_SignedPictures(t *testing.T) {
	app := limitApp(t)
	sender := as(t, testutil.User1, "")
	page := app.newPicturedPage(t)
	if err := redis.Conn.Set("rate:api:/files:user:"+testutil.User1.ID, 100, time.Minute); err != nil {
		t.Fatal(err)
	}

	assertAnswer(t, "without a signature", app.send(t, sender, http.MethodGet, "/v1/files/"+page+"?variant=thumb", ""), http.StatusTooManyRequests, "rate_limited")
	for who, sender := range map[string]auth{"nobody": {}, "the owner": sender} {
		assertAnswer(t, who, app.send(t, sender, http.MethodGet, app.fileStore(0).URL(page, files.KindThumb), ""), http.StatusOK, "")
	}
}
