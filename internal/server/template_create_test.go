package server

import (
	"encoding/base64"
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/shurco/firmisto/internal/testutil"
)

type pagedTemplate struct {
	ID        string `json:"id"`
	Documents []struct {
		ID string `json:"id"`
	} `json:"documents"`
	Content struct {
		Pages []struct {
			ID string `json:"id"`
		} `json:"pages"`
	} `json:"content"`
}

func pagedFrom(t *testing.T, got answer) (template pagedTemplate) {
	t.Helper()

	if err := json.Unmarshal(got.Data, &template); err != nil || got.status != http.StatusCreated {
		t.Fatalf("template: %d %.500s, %v, want 201", got.status, got.body, err)
	}
	return template
}

// templateFiles is the JSON of a template with these files.
func templateFiles(name string, files ...[]byte) string {
	list := make([]map[string]string, len(files))
	for i, file := range files {
		list[i] = map[string]string{"content_base64": base64.StdEncoding.EncodeToString(file)}
	}
	body, _ := json.Marshal(map[string]any{"name": name, "files": list})
	return string(body)
}

func TestCreateTemplate_FromFile(t *testing.T) {
	for name, body := range map[string]func(*testing.T) string{
		"form": func(t *testing.T) string { return fileForm(t, `{"name":"Lease"}`, sheet(1), sheet(2)) },
		"JSON": func(*testing.T) string { return templateFiles("Lease", sheet(1), sheet(2)) },
	} {
		t.Run(name, func(t *testing.T) {
			useDataDir(t)
			app := newAccessApp(t)
			user := as(t, testutil.User1, "")

			template := pagedFrom(t, app.send(t, user, http.MethodPost, "/v1/templates", body(t)))

			if len(template.Content.Pages) != 3 || len(template.Documents) != 3 {
				t.Errorf("template = %+v, want the pages of both files", template)
			}
			app.assert(t, as(t, testutil.User2, ""), http.MethodGet, "/v1/templates/"+template.ID, "", http.StatusNotFound, "not_found")
		})
	}
}

func TestCreateTemplate_RefusedFileLeavesNothing(t *testing.T) {
	useDataDir(t)
	app := newAccessApp(t)
	user := as(t, testutil.User1, "")
	before := app.count(t, "template", testutil.User1.OrganizationID)

	app.nothingStored(t, func() {
		for _, body := range []string{
			templateFiles("Lease", sheet(1), []byte("not a PDF")),
			templateFiles("", sheet(1)),
			`{"name":"Lease","files":[{"url":"http://example.com/x.pdf"}]}`,
			fileForm(t, `{"name":"Lease"}`),
		} {
			if got := app.send(t, user, http.MethodPost, "/v1/templates", body); got.status < 400 || got.status >= 500 {
				t.Errorf("%.80s: %d %s, want a refusal", body, got.status, got.body)
			}
		}
	})
	if after := app.count(t, "template", testutil.User1.OrganizationID); after != before {
		t.Errorf("templates = %d, want %d", after, before)
	}
}

// At most ten files, and 4 MB of what is not their content.
func TestCreateTemplate_Limits(t *testing.T) {
	useDataDir(t)
	app := newAccessApp(t)
	user := as(t, testutil.User1, "")

	app.nothingStored(t, func() {
		eleven := make([][]byte, 11)
		for i := range eleven {
			eleven[i] = sheet(1)
		}
		app.assert(t, user, http.MethodPost, "/v1/templates", templateFiles("Lease", eleven...), http.StatusBadRequest, "validation_failed")
		large := templateFiles(strings.Repeat("a", 4<<20), sheet(1))
		app.assert(t, user, http.MethodPost, "/v1/templates", large, http.StatusRequestEntityTooLarge, "validation_failed")
	})
}

// A retry after a crash finds the template and its files, and makes no second ones.
func TestIdempotency_TemplateFromFile(t *testing.T) {
	useDataDir(t)
	app := newAccessApp(t)
	user := as(t, testutil.User1, "")
	key, body := uuid.NewString(), templateFiles("Lease", sheet(2))

	first := pagedFrom(t, app.post(t, user, "/v1/templates", body, key))
	var files int
	count := func() (n int) {
		t.Helper()
		if err := app.pool.QueryRow(t.Context(), `SELECT count(*) FROM file`).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	files = count()
	app.running(t, key, "-1 second")

	again := pagedFrom(t, app.post(t, user, "/v1/templates", body, key))

	if again.ID != first.ID || len(again.Content.Pages) != 2 || count() != files {
		t.Errorf("retry = %+v with %d files, want %+v with %d", again, count(), first, files)
	}
}
