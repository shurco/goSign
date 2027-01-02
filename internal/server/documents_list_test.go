package server

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"testing"

	"github.com/shurco/firmisto/internal/testutil"
)

type paperList struct {
	Items []struct {
		paper
		LastEvent struct {
			Type     string  `json:"type"`
			At       string  `json:"at"`
			SignerID *string `json:"signer_id"`
		} `json:"last_event"`
		Signers []struct {
			ID    string `json:"id"`
			Name  string `json:"name"`
			State string `json:"state"`
			IsMe  bool   `json:"is_me"`
		} `json:"signers"`
	} `json:"items"`
	Counts     map[string]int `json:"counts"`
	NextCursor string         `json:"next_cursor"`
}

func (l paperList) ids() []string {
	ids := []string{}
	for _, item := range l.Items {
		ids = append(ids, item.ID)
	}
	return ids
}

func (a accessApp) papers(t *testing.T, sender auth, query string) paperList {
	t.Helper()

	got := a.send(t, sender, http.MethodGet, "/v1/documents?"+query, "")
	var list paperList
	if err := json.Unmarshal(got.Data, &list); err != nil || got.status != http.StatusOK {
		t.Fatalf("GET documents?%s: %d %s", query, got.status, got.body)
	}
	return list
}

func TestDocuments_Groups(t *testing.T) {
	useDataDir(t)
	o := newOffice(t, newAccessApp(t), "ann", "bob")
	me := strings.ToUpper(testutil.User2.Email) // the case of an address means nothing
	ann, bob, user2 := linkSigner("ann", "ann@example.com"), linkSigner("bob", ""), linkSigner("bob", me)

	mine := o.newPaper(t, o.owner, o.template, true, linkSigner("ann", me), bob)
	later := o.newPaper(t, o.owner, o.template, true, ann, user2) // the turn of Ann
	draft := o.newPaper(t, o.key, o.template, false, linkSigner("ann", me), bob)
	voided := o.newPaper(t, o.owner, o.template, true, linkSigner("ann", me), bob)
	o.assert(t, o.owner, http.MethodPost, "/v1/documents/"+voided.ID+"/void", `{"reason":"mistake"}`, http.StatusOK, "")
	signed := o.newPaper(t, o.owner, o.template, true, linkSigner("ann", me), bob) // User2 has signed, now it is the turn of Bob
	o.signPaper(t, o.token(t, o.owner, signed, 0), "ann")
	// The same person signs in another organization.
	elsewhere := newOffice(t, o.accessApp, "ann")
	elsewhere.newPaper(t, elsewhere.owner, elsewhere.template, true, linkSigner("ann", me))

	assert := func(name string, sender auth, want map[string][]string) {
		t.Helper()
		for group, ids := range want {
			list := o.papers(t, sender, "group="+group)
			if !slices.Equal(list.ids(), ids) {
				t.Errorf("%s: %q = %v, want %v", name, group, list.ids(), ids)
			}
			for group, ids := range want {
				if group != "" && list.Counts[group] != len(ids) {
					t.Errorf("%s: counts = %v, want %d of %s", name, list.Counts, len(ids), group)
				}
			}
		}
	}
	all := []string{signed.ID, voided.ID, draft.ID, later.ID, mine.ID} // the newest first
	assert("viewer", o.viewer, map[string][]string{
		"": all, "mine": {mine.ID}, "others": {signed.ID, later.ID}, "draft": {draft.ID}, "archive": {voided.ID},
	})
	nobodysTurn := map[string][]string{
		"": all, "mine": {}, "others": {signed.ID, later.ID, mine.ID}, "draft": {draft.ID}, "archive": {voided.ID},
	}
	assert("owner", o.owner, nobodysTurn)
	assert("key", o.key, nobodysTurn)

	list := o.papers(t, o.viewer, "")
	if first := list.Items[0]; first.Title != "Contract" || first.Status != "sent" || first.TemplateID == nil || *first.TemplateID != o.template ||
		first.LastEvent.Type != "signer.invited" || first.LastEvent.SignerID == nil || *first.LastEvent.SignerID != signed.Signers[1].ID ||
		len(first.Signers) != 2 || !first.Signers[0].IsMe || first.Signers[0].State != "signed" || first.Signers[1].IsMe || first.Signers[1].State != "invited" {
		t.Errorf("row = %+v", first)
	}

	o.exec(t, `UPDATE "user" SET email_verified = false WHERE id = $1`, testutil.User2.ID)
	assert("address not confirmed", o.viewer, nobodysTurn)
	if list := o.papers(t, o.viewer, ""); list.Items[0].Signers[0].IsMe {
		t.Error("an address that is not confirmed is me")
	}
	o.assert(t, o.viewer, http.MethodGet, "/v1/documents?group=all", "", http.StatusBadRequest, "validation_failed")
}

func TestDocuments_Search(t *testing.T) {
	useDataDir(t)
	o := newOffice(t, newAccessApp(t), "ann")
	titles := map[string]string{} // by id
	for title, email := range map[string]string{`100% of_it\`: "ann@example.com", "Lease": "zoe@example.com"} {
		body, _ := json.Marshal(map[string]string{"title": title})
		p := o.newPaper(t, o.owner, o.template, false, linkSigner("ann", email))
		o.assert(t, o.owner, http.MethodPatch, "/v1/documents/"+p.ID, string(body), http.StatusOK, "")
		titles[p.ID] = title
	}

	for search, want := range map[string]string{
		"": `100% of_it\,Lease`, "%": `100% of_it\`, "_": `100% of_it\`, `\`: `100% of_it\`, "lEASe": "Lease", "zoe@": "Lease",
		"signer ANN": `100% of_it\,Lease`, "nothing": "",
	} {
		list := o.papers(t, o.viewer, "q="+url.QueryEscape(search))
		var found []string
		for _, id := range list.ids() {
			found = append(found, titles[id])
		}
		slices.Sort(found)
		if got := strings.Join(found, ","); got != want {
			t.Errorf("%q: %s, want %s", search, got, want)
		}
		if list.Counts["draft"] != 2 {
			t.Errorf("%q: counts = %v, want those of the organization", search, list.Counts)
		}
	}
}

// Every document comes once, also if several have the same time.
func TestDocuments_Cursor(t *testing.T) {
	useDataDir(t)
	o := newOffice(t, newAccessApp(t), "ann")
	for i := range 5 {
		p := o.newPaper(t, o.owner, o.template, false, linkSigner("ann", ""))
		o.exec(t, `UPDATE document SET created_at = '2026-12-30T10:00:00.123456Z'::timestamptz + $2 * interval '1 second' WHERE id = $1`, p.ID, i/3)
	}
	want := o.papers(t, o.viewer, "").ids()

	var got []string
	cursor := ""
	for range 4 {
		list := o.papers(t, o.viewer, "limit=2&cursor="+cursor)
		got, cursor = append(got, list.ids()...), list.NextCursor
		if cursor == "" {
			break
		}
	}
	if len(want) != 5 || !slices.Equal(got, want) || cursor != "" {
		t.Errorf("in parts = %v, at once = %v, cursor at the end = %q", got, want, cursor)
	}
	for _, broken := range []string{"x", "1_2_3", "-1_00000000-0000-0000-0000-000000000000_0", fmt.Sprintf("%d_%s_0", uint64(1)<<62, want[0])} {
		for _, path := range []string{"/v1/documents", "/v1/events"} {
			o.assert(t, o.viewer, http.MethodGet, path+"?cursor="+broken, "", http.StatusBadRequest, "validation_failed")
		}
	}
}

// Who has the token can sign, and the answers are only for the signers and in the PDF.
func TestDocuments_ListNoTokens(t *testing.T) {
	useDataDir(t)
	o := newOffice(t, newAccessApp(t), "ann", "bob")
	p := o.newPaper(t, o.owner, o.template, true, linkSigner("ann", "ann@example.com"), linkSigner("bob", ""))
	tokens := []string{o.token(t, o.owner, p, 0), o.token(t, o.owner, p, 1)}
	o.signPaper(t, tokens[0], "ann")

	secrets := []string{"token", "Answer of ann", `"values"`, "/s/"}
	for _, token := range tokens {
		hash := sha256.Sum256([]byte(token))
		secrets = append(secrets, token, hex.EncodeToString(hash[:]))
	}
	for _, path := range []string{"", "/" + p.ID, "/" + p.ID + "/signers", "/" + p.ID + "/events"} {
		got := o.send(t, o.owner, http.MethodGet, "/v1/documents"+path, "")
		if got.status != http.StatusOK || !strings.Contains(got.body, p.Signers[0].ID) {
			t.Errorf("%s: %d %s, want the signer", path, got.status, got.body)
		}
		for _, secret := range secrets {
			if strings.Contains(got.body, secret) {
				t.Errorf("%s has %s: %s", path, secret, got.body)
			}
		}
	}
}

func TestTemplates_UsageCount(t *testing.T) {
	useDataDir(t)
	o := newOffice(t, newAccessApp(t), "ann")
	unused := o.newContract(t, o.owner, "ann")
	for range 2 {
		o.newPaper(t, o.owner, o.template, false, linkSigner("ann", ""))
	}

	for _, template := range o.templates(t, o.viewer, "").Items {
		want := map[string]int{o.template: 2, unused: 0}[template.ID]
		if template.UsageCount == nil || *template.UsageCount != want {
			t.Errorf("%s: usage_count = %v, want %d", template.ID, template.UsageCount, want)
		}
	}
}
