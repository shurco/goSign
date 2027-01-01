package server

import (
	"encoding/json"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/shurco/firmisto/internal/openapi"
	"github.com/shurco/firmisto/internal/testutil"
)

// listIDs reads one part of a list.
func (a accessApp) listIDs(t *testing.T, sender auth, path string) (ids []string, next string) {
	t.Helper()

	got := a.send(t, sender, http.MethodGet, path, "")
	var list struct {
		Items []struct {
			ID string `json:"id"`
		} `json:"items"`
		NextCursor string `json:"next_cursor"`
	}
	if err := json.Unmarshal(got.Data, &list); err != nil || got.status != http.StatusOK {
		t.Fatalf("GET %s: %d %s", path, got.status, got.body)
	}
	for _, item := range list.Items {
		ids = append(ids, item.ID)
	}
	return ids, list.NextCursor
}

// What is made between two parts of a list, the newest first, does not move the second part.
func TestList_CursorStableOnInsert(t *testing.T) {
	app := newAccessApp(t)
	user := as(t, testutil.User1, "")

	for path, insert := range map[string]string{
		"/v1/documents":                    `INSERT INTO document (organization_id, title, locale, snapshot) VALUES ($1, 'Lease', 'en', '{"version":1}')`,
		"/v1/templates":                    `INSERT INTO template (slug, name, source, organization_id) VALUES (gen_random_uuid(), 'Lease', 'web', $1)`,
		"/v1/templates?sort_by=created_at": `INSERT INTO template (slug, name, source, organization_id) VALUES (gen_random_uuid(), 'Lease', 'web', $1)`,
		"/v1/settings/webhooks":            `INSERT INTO webhook (organization_id, url, secret, enabled) VALUES ($1, 'https://a.example', 's', false)`,
		"/v1/settings/api":                 `INSERT INTO api_key (organization_id, name, key_hash) VALUES ($1, 'k', gen_random_uuid()::text)`,
	} {
		for range 4 {
			app.exec(t, insert, testutil.User1.OrganizationID)
		}
		join := "?"
		if strings.Contains(path, "?") {
			join = "&"
		}
		all, _ := app.listIDs(t, user, path+join+"limit=100")
		first, next := app.listIDs(t, user, path+join+"limit=2")
		app.exec(t, insert, testutil.User1.OrganizationID)
		rest, _ := app.listIDs(t, user, path+join+"limit=100&cursor="+next)
		if next == "" || !slices.Equal(append(first, rest...), all) {
			t.Errorf("%s: parts %v and %v, want %v", path, first, rest, all)
		}
		app.assert(t, user, http.MethodGet, path+join+"cursor=%21", "", http.StatusBadRequest, "validation_failed")
	}

	// A cursor belongs to its order.
	_, next := app.listIDs(t, user, "/v1/templates?sort_by=name&limit=1")
	app.assert(t, user, http.MethodGet, "/v1/templates?sort_by=created_at&cursor="+next, "", http.StatusBadRequest, "validation_failed")
}

// The other orders of templates go part by part too. Equal names are told apart by their ids.
func TestList_TemplateOrders(t *testing.T) {
	app := newAccessApp(t)
	user := as(t, testutil.User1, "")
	for range 3 {
		app.exec(t, `INSERT INTO template (slug, name, source, organization_id) VALUES (gen_random_uuid(), 'Lease', 'web', $1)`,
			testutil.User1.OrganizationID)
	}

	for _, order := range []string{"sort_by=created_at&sort_order=asc", "sort_by=name&sort_order=asc", "sort_by=name&sort_order=desc"} {
		path := "/v1/templates?" + order
		all, _ := app.listIDs(t, user, path+"&limit=100")
		var parts []string
		for cursor := ""; len(parts) <= len(all); {
			ids, next := app.listIDs(t, user, path+"&limit=2&cursor="+cursor)
			parts = append(parts, ids...)
			if cursor = next; next == "" {
				break
			}
		}
		if !slices.Equal(parts, all) {
			t.Errorf("%s: parts %v, want %v", order, parts, all)
		}
	}
}

// A cursor of one organization shows another one its own rows only.
func TestList_ForeignCursor(t *testing.T) {
	app := newAccessApp(t)
	ours, theirs := as(t, testutil.User1, ""), as(t, testutil.User2, "")

	for path, insert := range map[string]string{
		"/v1/documents": `INSERT INTO document (organization_id, title, locale, snapshot) VALUES ($1, 'Lease', 'en', '{"version":1}')`,
		"/v1/templates": `INSERT INTO template (slug, name, source, organization_id) VALUES (gen_random_uuid(), 'Lease', 'web', $1)`,
	} {
		for range 2 {
			app.exec(t, insert, testutil.User2.OrganizationID)
			app.exec(t, insert, testutil.User1.OrganizationID)
		}
		own, _ := app.listIDs(t, theirs, path+"?limit=100")
		_, next := app.listIDs(t, ours, path+"?limit=1")
		got, _ := app.listIDs(t, theirs, path+"?limit=100&cursor="+next)

		if next == "" || slices.ContainsFunc(got, func(id string) bool { return !slices.Contains(own, id) }) {
			t.Errorf("%s: %v with the cursor of another organization, want only %v", path, got, own)
		}
	}
}

// Every refusal of a public route has a code that tells it apart.
func TestErrors_HaveCode(t *testing.T) {
	var spec struct {
		Paths map[string]map[string]any `json:"paths"`
	}
	if err := json.Unmarshal(openapi.Spec, &spec); err != nil {
		t.Fatalf("openapi.json: %v", err)
	}
	app := newAccessApp(t)
	key := app.asKey(t, testutil.User1.OrganizationID)
	const missing = "00000000-0000-0000-0000-000000000000"

	for path, operations := range spec.Paths {
		path = pathParameter.ReplaceAllString(path, missing)
		for method := range operations {
			method = strings.ToUpper(method)
			for name, sender := range map[string]auth{"nobody": {}, "unknown key": {"X-API-Key", "x"}, "key": key} {
				got := app.send(t, sender, method, path, `{`)
				if got.status >= http.StatusBadRequest && got.Code == "" {
					t.Errorf("%s: %s %s: %d %s, want a code", name, method, path, got.status, got.body)
				}
				if name != "key" && got.status < http.StatusBadRequest {
					t.Errorf("%s: %s %s: %d, want a refusal", name, method, path, got.status)
				}
			}
		}
	}
	app.assert(t, key, http.MethodGet, "/v1/nothing", "", http.StatusNotFound, "not_found")
}
