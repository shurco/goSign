package server

import (
	"net/http"
	"testing"

	"github.com/shurco/firmisto/internal/testutil"
)

// The validate tags of a body are checked, and nothing is written before that.
func TestRequests_Validated(t *testing.T) {
	app := newAccessApp(t)
	admin := as(t, testutil.AdminUser, "")
	before := app.data(t, "")
	for _, r := range []settingsRequest{
		{http.MethodPost, "/v1/settings/api", `{}`},
		{http.MethodPost, "/v1/settings/api", `{"name":""}`},
		{http.MethodPost, "/v1/settings/api", `{"name":"  "}`},
		{http.MethodPut, "/v1/server/settings/storage", `{}`},
		{http.MethodPut, "/v1/server/settings/storage", `{"provider":"ftp"}`},
		{http.MethodPut, "/v1/server/settings/storage", `{"provider":"s3","endpoint":"minio:9000"}`},
		{http.MethodPut, "/v1/server/settings/storage", `{"provider":"s3","endpoint":"https://minio.example/path"}`},
		{http.MethodPut, "/v1/server/settings/storage", `{"provider":"s3","region":"evil.example/"}`},
		{http.MethodPost, "/v1/server/settings/storage/test", `{"provider":"gcs"}`},
		{http.MethodPost, "/v1/settings/webhooks", `{"url":"https://hook.example","events":[]}`},
		{http.MethodPost, "/v1/templates/folders", `{"name":""}`},
		{http.MethodPost, "/v1/templates/from-file", `{"name":"New"}`},             // no file
		{http.MethodPost, "/v1/templates/from-file", form(t, []byte("%PDF"), nil)}, // no name
		{http.MethodPost, "/v1/templates/favorites", `{}`},
		{http.MethodPost, "/v1/documents", `{}`},
		{http.MethodPost, acceptPath, `{}`},
	} {
		app.assert(t, admin, r.method, r.path, r.body, http.StatusBadRequest, "validation_failed")
	}
	app.assertUnchanged(t, "requests that are not valid", "", before)
}
