package server

import (
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/shurco/gosign/internal/testutil"
)

// secretParameter tells whether the value of a path parameter lets people in. Any new name counts
// as a secret until it is added here.
func secretParameter(name string) bool {
	return !slices.Contains([]string{"id", "name"}, name) && !strings.HasSuffix(name, "_id")
}

func TestRoutes_LogHidesSecrets(t *testing.T) {
	testutil.UseRedis(t)
	log := testutil.CaptureLog(t)
	app := newAccessApp(t)
	const secret = "s3cret-value"

	routes := 0
	for _, route := range registeredRoutes(app.App) {
		method, pattern, _ := strings.Cut(route, " ")
		parts := strings.Split(pattern, "/")
		hidden := false
		for i, part := range parts {
			if name, ok := strings.CutPrefix(part, ":"); ok {
				parts[i] = "00000000-0000-4000-8000-000000000000"
				if secretParameter(name) {
					parts[i], hidden = secret, true
				}
			}
		}
		if !hidden {
			continue
		}
		routes++
		path := strings.Join(parts, "/")
		if method == "USE" {
			method = http.MethodGet
		}
		for _, path := range []string{path, path + "/unknown", strings.ToUpper(path)} {
			log.Reset()
			app.send(t, auth{}, method, path, `{}`)
			if got := log.String(); strings.Contains(strings.ToLower(got), secret) || !strings.Contains(got, "/***") {
				t.Errorf("%s %s: log = %s, want *** in the place of the secret: add the route to secretPath in pkg/utils/webutil/response.go", method, path, got)
			}
		}
	}
	if routes < 15 {
		t.Errorf("%d routes with a secret, want at least 7 of /v1/sign, 6 of /v1/public/sign and 2 of /embed", routes)
	}
}
