package server

import (
	"encoding/json"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/shurco/gosign/internal/models"
	"github.com/shurco/gosign/internal/testutil"
)

type templateList struct {
	Items  []models.Template `json:"items"`
	Total  int               `json:"total"`
	Limit  int               `json:"limit"`
	Offset int               `json:"offset"`
}

// names returns the names of the templates, sorted, so that the order does not matter.
func (l templateList) names() []string {
	names := []string{}
	for _, item := range l.Items {
		names = append(names, item.Name)
	}
	slices.Sort(names)
	return names
}

func (a accessApp) templates(t *testing.T, sender auth, query string) templateList {
	t.Helper()

	got := a.send(t, sender, http.MethodGet, "/v1/templates?"+query, "")
	var list templateList
	if err := json.Unmarshal(got.Data, &list); err != nil || got.status != http.StatusOK {
		t.Fatalf("GET templates?%s: %d %s", query, got.status, got.body)
	}
	return list
}

func TestTemplates_List(t *testing.T) {
	app := newAccessApp(t)
	key := app.asKey(t, testutil.User1.OrganizationID)
	want := app.newTemplate(t, key)
	app.newTemplate(t, as(t, testutil.User2, ""))

	for _, query := range []string{"", "limit=0", "limit=-1&offset=-1", "limit=x&offset=x", "query=min"} {
		if got := app.templates(t, key, query); got.Total != 1 || len(got.Items) != 1 || got.Items[0].ID != want || got.Limit != 20 || got.Offset != 0 {
			t.Errorf("%q: %+v, want only %s", query, got, want)
		}
	}

	// A page after the last one is an empty list, not null.
	if got := app.send(t, key, http.MethodGet, "/v1/templates?offset=1", ""); !strings.Contains(got.body, `"items":[]`) || !strings.Contains(got.body, `"total":1`) {
		t.Errorf("after the end: %s", got.body)
	}
	for _, path := range []string{"/v1/templates/search", "/v1/templates/favorites"} {
		app.assert(t, key, http.MethodGet, path, "", http.StatusNotFound, "not_found")
	}
}

// Every template is on exactly one page, also when the sorted values are the same.
func TestListTemplates_Paging(t *testing.T) {
	app := newAccessApp(t)
	user := as(t, testutil.User1, "")
	const total = 105
	app.exec(t, `
		INSERT INTO template (slug, name, source, organization_id, schema, fields, submitters)
		SELECT gen_random_uuid(), 'Lease', 'web', $1, '[]', '[]', '[]' FROM generate_series(1, $2)
	`, testutil.User1.OrganizationID, total)

	for _, sort := range []string{"", "name", "created_at", "updated_at"} {
		for _, order := range []string{"asc", "desc"} {
			seen := map[string]bool{}
			for offset := 0; offset < total; offset += 10 {
				page := app.templates(t, user, "sort_by="+sort+"&sort_order="+order+"&limit=10&offset="+strconv.Itoa(offset))
				if page.Total != total || page.Limit != 10 || page.Offset != offset {
					t.Fatalf("page at %d: total %d, limit %d, offset %d", offset, page.Total, page.Limit, page.Offset)
				}
				for _, item := range page.Items {
					seen[item.ID] = true
				}
			}
			if len(seen) != total {
				t.Errorf("sort by %q %s: %d different templates on the pages, want %d", sort, order, len(seen), total)
			}
		}
	}

	// The answer says that the limit was cut and that there is more.
	if got := app.templates(t, user, "limit=1000"); len(got.Items) != 100 || got.Limit != 100 || got.Total != total {
		t.Errorf("limit=1000: %d items, limit %d, total %d", len(got.Items), got.Limit, got.Total)
	}
}

func TestListTemplates_Filters(t *testing.T) {
	app := newAccessApp(t)
	user := as(t, testutil.User1, "")
	app.exec(t, `
		INSERT INTO template (slug, name, source, organization_id, schema, fields, submitters, category, tags)
		SELECT gen_random_uuid(), n, 'web', $1, '[]', '[]', '[]', c, string_to_array(tags, ' ')
		FROM (VALUES ('Lease', 'legal', 'rent home'), ('Lease 100%', 'business', 'rent'), ('Offer \ old', 'business', NULL)) v(n, c, tags)
	`, testutil.User1.OrganizationID)

	for query, want := range map[string][]string{
		"query=LEASE":                             {"Lease", "Lease 100%"},
		"query=" + url.QueryEscape("%"):           {"Lease 100%"},
		"query=" + url.QueryEscape(`\`):           {`Offer \ old`},
		"query=_":                                 {},
		"category=business":                       {"Lease 100%", `Offer \ old`},
		"tags=rent":                               {"Lease", "Lease 100%"},
		"tags=" + url.QueryEscape("rent, home,"):  {"Lease"},
		"query=lease&category=business&tags=rent": {"Lease 100%"},
		"favorites=true":                          {},
	} {
		if got := app.templates(t, user, query); !slices.Equal(got.names(), want) || got.Total != len(want) {
			t.Errorf("%s: %v, total %d, want %v", query, got.names(), got.Total, want)
		}
	}
}

func TestFavorites_List(t *testing.T) {
	app := newAccessApp(t)
	org := app.organization(t, models.OrganizationRoleViewer)
	template := app.newTemplate(t, as(t, testutil.User1, org))
	app.newTemplate(t, as(t, testutil.User1, org))
	viewer := as(t, testutil.User2, org)
	assert := func(step string, sender auth, want ...string) {
		t.Helper()
		got := app.templates(t, sender, "favorites=true")
		if got.Total != len(want) || len(got.Items) != len(want) || len(want) == 1 && (got.Items[0].ID != want[0] || !got.Items[0].IsFavorite) {
			t.Errorf("%s: %+v, want %v", step, got, want)
		}
	}

	add := `{"template_id":"` + template + `"}`
	app.assert(t, viewer, http.MethodPost, "/v1/templates/favorites", add, http.StatusCreated, "")
	app.assert(t, viewer, http.MethodPost, "/v1/templates/favorites", add, http.StatusCreated, "") // a double click
	assert("added", viewer, template)
	assert("another user", as(t, testutil.User1, org))
	// Favorites of the same person in another organization are not mixed in.
	assert("at home", as(t, testutil.User2, ""))

	app.exec(t, `UPDATE template SET archived_at = now() WHERE id = $1`, template)
	assert("archived", viewer)
	app.exec(t, `UPDATE template SET archived_at = NULL WHERE id = $1`, template)

	app.assert(t, as(t, testutil.User1, org), http.MethodPost, "/v1/templates/favorites", add, http.StatusCreated, "")
	app.assert(t, viewer, http.MethodDelete, "/v1/templates/favorites/"+template, "", http.StatusOK, "")
	app.assert(t, viewer, http.MethodDelete, "/v1/templates/favorites/"+template, "", http.StatusOK, "")
	assert("removed", viewer)
	assert("of a colleague", as(t, testutil.User1, org), template)
}

func TestAPIKey_FavoritesSearch(t *testing.T) {
	app := newAccessApp(t)
	key := app.asKey(t, testutil.AdminUser.OrganizationID)

	app.assert(t, key, http.MethodGet, "/v1/templates?favorites=true", "", http.StatusBadRequest, "validation_failed")
	app.assert(t, key, http.MethodGet, "/v1/templates?favorites=false", "", http.StatusOK, "")
}

func TestCreateTemplate_Name(t *testing.T) {
	app := newAccessApp(t)
	user := as(t, testutil.User1, "")

	for _, body := range []string{`{}`, `{"name":""}`, `{"name":"` + strings.Repeat("я", 256) + `"}`, `{"name":"x","category":"` + strings.Repeat("c", 101) + `"}`, `[]`} {
		app.assert(t, user, http.MethodPost, "/v1/templates", body, http.StatusBadRequest, "validation_failed")
	}
	app.assert(t, user, http.MethodPost, "/v1/templates", `{"name":"`+strings.Repeat("я", 255)+`"}`, http.StatusCreated, "")
	app.assert(t, user, http.MethodPost, "/v1/templates/empty", `{"name":"x"}`, http.StatusNotFound, "not_found")
}
