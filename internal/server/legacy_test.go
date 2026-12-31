package server

import (
	"encoding/json"
	"fmt"
	"maps"
	"net/http"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/shurco/gosign/internal/testutil"
)

// keys lists the places of all keys in a JSON value, as submitters.name. A list has the keys of its
// first item.
func keys(value any, place string) []string {
	var found []string
	switch value := value.(type) {
	case []any:
		if len(value) > 0 {
			return keys(value[0], place)
		}
	case map[string]any:
		for key, inner := range value {
			found = append(append(found, place+key), keys(inner, place+key+".")...)
		}
	}
	return found
}

// sampleKeys are the keys of an answer as the old code gave it.
func sampleKeys(t *testing.T, name string) []string {
	t.Helper()

	raw, err := os.ReadFile("../handlers/legacy/testdata/" + name + ".json")
	if err != nil {
		t.Fatal(err)
	}
	var sample any
	if err := json.Unmarshal(raw, &sample); err != nil {
		t.Fatalf("%s: %v", name, err)
	}
	return keys(sample, "")
}

func answerKeys(t *testing.T, got answer, status int, message string) []string {
	t.Helper()

	var data any
	if err := json.Unmarshal(got.Data, &data); err != nil || got.status != status || !strings.Contains(got.body, `"message":"`+message+`"`) {
		t.Fatalf("%d %s, want %d %s", got.status, got.body, status, message)
	}
	return keys(data, "")
}

func assertKeys(t *testing.T, name string, got []string) {
	t.Helper()

	want := sampleKeys(t, name)
	slices.Sort(got)
	slices.Sort(want)
	if !slices.Equal(got, want) {
		t.Errorf("%s: keys = %q, want %q", name, got, want)
	}
}

func TestLegacy_ResponseShape(t *testing.T) {
	useFixtureFiles(t)
	app := newAccessApp(t)
	admin := as(t, testutil.AdminUser, "")
	get := func(sender auth, path, message string) []string {
		t.Helper()
		return answerKeys(t, app.send(t, sender, http.MethodGet, path, ""), http.StatusOK, message)
	}

	body := `{"template_id":"` + fixtureTemplate + `","signing_mode":"parallel","submitters":[{"name":"A"},{"name":"B"},{"name":"C"}]}`
	created := app.send(t, admin, http.MethodPost, "/v1/signing-links", body)
	assertKeys(t, "create", answerKeys(t, created, http.StatusCreated, "signing_link_created"))
	var doc document
	if err := json.Unmarshal(created.Data, &doc); err != nil {
		t.Fatal(err)
	}
	assertKeys(t, "list", get(admin, "/v1/signing-links", "signing_links"))

	app.sign(t, doc.Links[0].Slug, "open")
	page := get(auth{}, "/v1/public/sign/"+doc.Links[0].Slug, "ok")
	for _, key := range sampleKeys(t, "sign") {
		if !slices.Contains(page, key) { // the fields can have more keys than the sample
			t.Errorf("sign: no key %s", key)
		}
	}
	for _, key := range []string{"answers", "draft", "consent.version", "consent.texts.en"} {
		if !slices.Contains(page, key) {
			t.Errorf("sign: no new key %s", key)
		}
	}
	for _, action := range []struct {
		signer        int
		path, message string
	}{{0, "open", "opened"}, {0, "update", "updated"}, {0, "complete", "completed"}, {1, "decline", "declined"}} {
		got := answerKeys(t, app.sign(t, doc.Links[action.signer].Slug, action.path), http.StatusOK, action.message)
		if !slices.Equal(got, []string{"slug"}) {
			t.Errorf("%s: keys = %q, want the slug", action.path, got)
		}
	}
	assertKeys(t, "detail", get(admin, "/v1/signing-links/"+doc.ID, "signing_link"))

	finished := app.newDocument(t, admin, fixtureTemplate, 3)
	app.signAll(t, finished)
	assertKeys(t, "finished", get(auth{}, "/v1/public/sign/"+finished.Links[2].Slug, "ok"))
}

// The states of the new documents in the words of the old pages.
func TestLegacy_States(t *testing.T) {
	useFixtureFiles(t)
	app := newAccessApp(t)
	admin := as(t, testutil.AdminUser, "")

	type row struct {
		ID         string  `json:"submission_id"`
		Status     string  `json:"status"`
		Completed  int     `json:"completed_count"`
		Total      int     `json:"total_count"`
		CreatedIP  string  `json:"created_ip"`
		TemplateID *string `json:"template_id"`
		Submitters []struct {
			Status    string `json:"status"`
			OpenedIP  string `json:"opened_ip"`
			Reason    string `json:"decline_reason"`
			Completed string `json:"completed_at"`
		} `json:"submitters"`
	}
	want := map[string]string{} // the states by the id of the document
	for name, step := range map[string]struct {
		change func(doc document)
		states string
	}{
		"sent":     {func(document) {}, "pending 0/3 pending pending pending"},
		"opened":   {func(doc document) { app.sign(t, doc.Links[1].Slug, "open") }, "in_progress 0/3 pending opened pending"},
		"signed":   {func(doc document) { app.sign(t, doc.Links[0].Slug, "complete") }, "in_progress 1/3 completed pending pending"},
		"declined": {func(doc document) { app.sign(t, doc.Links[2].Slug, "decline") }, "declined 0/3 pending pending declined"},
		"finished": {func(doc document) { app.signAll(t, doc) }, "completed 3/3 completed completed completed"},
		"voided": {func(doc document) {
			app.assert(t, admin, http.MethodPost, "/v1/documents/"+doc.ID+"/void", `{"reason":"mistake"}`, http.StatusOK, "")
		}, "cancelled 0/3 pending pending pending"},
	} {
		doc := app.newDocument(t, admin, fixtureTemplate, 3)
		step.change(doc)
		want[doc.ID] = step.states

		var detail row
		got := app.send(t, admin, http.MethodGet, "/v1/signing-links/"+doc.ID, "")
		if err := json.Unmarshal(got.Data, &detail); err != nil || len(detail.Submitters) != 3 || detail.CreatedIP != "0.0.0.0" {
			t.Fatalf("%s: %d %s", name, got.status, got.body)
		}
		if name == "opened" && detail.Submitters[1].OpenedIP != "0.0.0.0" || name == "declined" && detail.Submitters[2].Reason != "no" {
			t.Errorf("%s: %s, want the address and the reason", name, got.body)
		}
		if name == "signed" && !strings.HasSuffix(detail.Submitters[0].Completed, "Z") {
			t.Errorf("signed at %q, want UTC with the zone", detail.Submitters[0].Completed)
		}
	}
	var draft paper
	for range 2 { // no drafts in the list, also not a withdrawn one
		draft = paperFrom(t, app.send(t, admin, http.MethodPost, "/v1/documents", `{"template_id":"`+fixtureTemplate+`"}`), http.StatusCreated)
	}
	app.assert(t, admin, http.MethodPost, "/v1/documents/"+draft.ID+"/void", "", http.StatusOK, "")
	app.exec(t, `DELETE FROM template WHERE id = $1`, fixtureTemplate)

	states := map[string]string{}
	for page := 1; page <= 4; page++ {
		got := app.send(t, admin, http.MethodGet, fmt.Sprintf("/v1/signing-links?page=%d&page_size=2", page), "")
		var list struct {
			Items []row `json:"items"`
		}
		if err := json.Unmarshal(got.Data, &list); err != nil || (len(list.Items) == 2) != (page <= 3) {
			t.Fatalf("page %d: %d %s, want two documents on the first three pages", page, got.status, got.body)
		}
		for _, item := range list.Items {
			state := fmt.Sprintf("%s %d/%d", item.Status, item.Completed, item.Total)
			for _, signer := range item.Submitters {
				state += " " + signer.Status
			}
			states[item.ID] = state
			if item.TemplateID != nil {
				t.Errorf("template_id = %q, want null without the template", *item.TemplateID)
			}
		}
	}
	if !maps.Equal(states, want) {
		t.Errorf("states = %q, want %q", states, want)
	}
}

// Signers with an address get an email as soon as the server can send one, and the links come in the
// order of the request in any case.
func TestLegacy_Create(t *testing.T) {
	app := newAccessApp(t)
	user := as(t, testutil.User1, "")
	template := app.newContract(t, user, "second", "first") // the ids of the roles have another order
	signers := []string{`{"name":"Ann","email":"ann@example.com"}`, `{"name":"Bob"}`}

	app.newLinks(t, user, template, "parallel", signers...) // without a mail server
	mail := app.useMail(t)
	app.assertRecipients(t, "no mail server", mail.Run(t))
	doc := app.newLinks(t, user, template, "parallel", signers...)
	if slug := mail.One(t, "ann@example.com").Link(t, "/s/"); slug != doc.Links[0].Slug {
		t.Errorf("link in the email = %s, want the first one of %+v", slug, doc.Links)
	}
	if page := app.oldPage(t, doc.Links[1].Slug); page.Submitter["name"] != "Bob" {
		t.Errorf("the second link belongs to %v, want Bob", page.Submitter["name"])
	}

	before := app.documentData(t)
	for name, r := range map[string]struct {
		body, code string
		status     int
	}{
		"one signer too few": {`{"template_id":"` + template + `","submitters":[{"name":"Ann"}]}`, "validation_failed", http.StatusBadRequest},
		"wrong address":      {`{"template_id":"` + template + `","submitters":[{"email":"ann"},{}]}`, "validation_failed", http.StatusBadRequest},
		"foreign template":   {`{"template_id":"` + fixtureTemplate + `","submitters":[{},{},{}]}`, "not_found", http.StatusNotFound},
		"no template":        {`{"template_id":"abc","submitters":[{}]}`, "not_found", http.StatusNotFound},
	} {
		assertAnswer(t, name, app.send(t, user, http.MethodPost, "/v1/signing-links", r.body), r.status, r.code)
	}
	app.exec(t, `UPDATE template SET content = jsonb_set(content, '{fields}', '[]') WHERE id = $1`, template)
	assertAnswer(t, "no fields", app.send(t, user, http.MethodPost, "/v1/signing-links", `{"template_id":"`+template+`","submitters":[{},{}]}`), http.StatusUnprocessableEntity, "fields_invalid")
	if app.documentData(t) != before {
		t.Error("a refused request has stored something")
	}
}
