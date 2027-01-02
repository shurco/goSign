package server

import (
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/shurco/firmisto/internal/testutil"
)

func TestDocuments_Events(t *testing.T) {
	useDataDir(t)
	o := newOffice(t, newAccessApp(t), "ann")
	p := o.newPaper(t, o.owner, o.template, true, linkSigner("ann", "ann@example.com"))
	o.signPaper(t, o.token(t, o.key, p, 0), "ann")

	type journal struct {
		Items []struct {
			Seq      int     `json:"seq"`
			Type     string  `json:"type"`
			At       string  `json:"at"`
			SignerID *string `json:"signer_id"`
			Actor    struct {
				Kind string `json:"kind"`
				Name string `json:"name"`
			} `json:"actor"`
			IP   string `json:"ip"`
			Hash string `json:"hash"`
		} `json:"items"`
		Chain struct {
			OK       bool   `json:"ok"`
			Events   int    `json:"events"`
			Head     string `json:"head"`
			BrokenAt int    `json:"broken_at"`
			Reason   string `json:"reason"`
		} `json:"chain"`
	}
	read := func() (j journal) {
		t.Helper()
		got := o.send(t, o.viewer, http.MethodGet, "/v1/documents/"+p.ID+"/events", "")
		if err := json.Unmarshal(got.Data, &j); err != nil || got.status != http.StatusOK {
			t.Fatalf("events: %d %s", got.status, got.body)
		}
		return j
	}

	got := read()
	var lines []string
	for _, e := range got.Items {
		lines = append(lines, fmt.Sprintf("%d %s %s %s", e.Seq, e.Type, e.Actor.Kind, e.Actor.Name))
		if !strings.HasSuffix(e.At, "Z") || (e.SignerID != nil) != strings.HasPrefix(e.Type, "signer.") {
			t.Errorf("event = %+v, want the time in UTC, and a signer in events of signers", e)
		}
	}
	want := []string{
		"1 document.created user User One", "2 document.sent user User One", "3 signer.invited user User One",
		// The answer to the creation has signing_url, and then the test asks for the link once more.
		"4 signer.link_issued user User One", "5 signer.link_issued api_key ",
		"6 signer.opened signer Signer ann", "7 signer.signed signer Signer ann", "8 document.completed signer Signer ann",
	}
	if !slices.Equal(lines, want) {
		t.Errorf("events = %q, want %q", lines, want)
	}
	if last := got.Items[7]; !got.Chain.OK || got.Chain.Events != 8 || got.Chain.Head != last.Hash || last.IP != "192.0.2.7" {
		t.Errorf("chain = %+v, last event = %+v", got.Chain, last)
	}

	o.exec(t, `ALTER TABLE document_event DISABLE TRIGGER USER`)
	o.exec(t, `UPDATE document_event SET body = '{}' WHERE document_id = $1 AND seq = 6`, p.ID)
	if got := read(); got.Chain.OK || got.Chain.BrokenAt != 6 || got.Chain.Reason != "hash" || len(got.Items) != 8 {
		t.Errorf("changed journal: chain = %+v with %d events, want a break at 6", got.Chain, len(got.Items))
	}
}

func TestStats_Shape(t *testing.T) {
	useDataDir(t)
	o := newOffice(t, newAccessApp(t), "ann", "bob")
	ann, bob := linkSigner("ann", ""), linkSigner("bob", "")
	o.exec(t, `UPDATE template SET archived_at = now() WHERE id = $1`, o.newTemplate(t, o.owner))
	send := func() paper { return o.newPaper(t, o.owner, o.template, true, ann, bob) }

	for _, path := range []string{"", "/void"} { // a draft does not count, also not a withdrawn one
		draft := o.newPaper(t, o.owner, o.template, false, ann, bob)
		if path != "" {
			o.assert(t, o.owner, http.MethodPost, "/v1/documents/"+draft.ID+path, "", http.StatusOK, "")
		}
	}
	send()
	inProgress := send()
	o.signPaper(t, o.token(t, o.owner, inProgress, 0), "ann")
	completed := send()
	for i, role := range []string{"ann", "bob"} {
		o.signPaper(t, o.token(t, o.owner, completed, i), role)
	}
	o.assert(t, o.owner, http.MethodPost, "/v1/documents/"+send().ID+"/void", `{"reason":"mistake"}`, http.StatusOK, "")

	for name, r := range map[string]struct {
		sender auth
		want   string
	}{
		"viewer": {o.viewer, `{"total_submissions":4,"pending_submissions":1,"in_progress_submissions":1,"completed_submissions":1,"total_templates":1,"total_submitters":8}`},
		"key":    {o.key, `{"total_submissions":4,"pending_submissions":1,"in_progress_submissions":1,"completed_submissions":1,"total_templates":1,"total_submitters":8}`},
		"author at home": {as(t, testutil.User1, ""),
			`{"total_submissions":0,"pending_submissions":0,"in_progress_submissions":0,"completed_submissions":0,"total_templates":0,"total_submitters":0}`},
	} {
		if got := o.send(t, r.sender, http.MethodGet, "/v1/stats", ""); got.status != http.StatusOK || string(got.Data) != r.want {
			t.Errorf("%s: %d %s, want %s", name, got.status, got.Data, r.want)
		}
	}
}

func TestEvents_Feed(t *testing.T) {
	useDataDir(t)
	o := newOffice(t, newAccessApp(t), "ann")
	first := o.newPaper(t, o.owner, o.template, true, linkSigner("ann", ""))
	o.signPaper(t, o.token(t, o.owner, first, 0), "ann")
	second := o.newPaper(t, o.key, o.template, false, linkSigner("ann", ""))

	type feed struct {
		Items []struct {
			ID           string `json:"id"`
			Type         string `json:"type"`
			Message      string `json:"message"`
			DocumentName string `json:"document_name"`
			SignerName   string `json:"signer_name"`
			CreatedAt    string `json:"created_at"`
			IP           string `json:"ip"`
			Location     string `json:"location"`
		} `json:"items"`
		NextCursor string `json:"next_cursor"`
	}
	read := func(sender auth, query string) (f feed) {
		t.Helper()
		got := o.send(t, sender, http.MethodGet, "/v1/events?"+query, "")
		if err := json.Unmarshal(got.Data, &f); err != nil || got.status != http.StatusOK {
			t.Fatalf("events?%s: %d %s", query, got.status, got.body)
		}
		return f
	}
	lines := func(f feed) []string {
		lines := []string{}
		for _, item := range f.Items {
			lines = append(lines, item.ID+" "+item.Type)
		}
		return lines
	}

	// 3 is signer.invited, 4 and 5 are signer.link_issued, they stay in the journal.
	want := []string{
		second.ID + ":1 submission_created", first.ID + ":8 submission_completed", first.ID + ":7 submitter_completed",
		first.ID + ":6 submitter_opened", first.ID + ":2 submission_sent", first.ID + ":1 submission_created",
	}
	for name, sender := range map[string]auth{"viewer": o.viewer, "key": o.key} {
		got := read(sender, "")
		if !slices.Equal(lines(got), want) || got.NextCursor != "" {
			t.Errorf("%s: feed = %+v, want %q", name, got, want)
		}
	}
	signed := read(o.viewer, "").Items[2]
	if signed.Message != "Signer completed the document" || signed.DocumentName != "Contract" || !strings.HasSuffix(signed.CreatedAt, "Z") ||
		signed.IP != "192.0.2.7" || signed.Location != "Paris, France" || signed.SignerName != "Signer ann" {
		t.Errorf("signature = %+v", signed)
	}
	if created := read(o.viewer, "").Items[0]; created.SignerName != "" {
		t.Errorf("creation = %+v, want no signer", created)
	}
	if home := o.send(t, as(t, testutil.User2, ""), http.MethodGet, "/v1/events", ""); !strings.Contains(home.body, `"items":[]`) {
		t.Errorf("events at home: %s, want none", home.body)
	}

	// The signature and the end of the document have the same time.
	var parts []string
	for f := read(o.viewer, "limit=2"); ; f = read(o.viewer, "limit=2&cursor="+f.NextCursor) {
		if parts = append(parts, lines(f)...); f.NextCursor == "" || len(parts) > len(want) {
			break
		}
	}
	if !slices.Equal(parts, want) {
		t.Errorf("in parts = %q, want %q", parts, want)
	}
}
