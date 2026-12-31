package server

import (
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json"
	"maps"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"google.golang.org/grpc"

	workerv1 "github.com/shurco/gosign/internal/rpc/workerv1"
	"github.com/shurco/gosign/internal/testutil"
	"github.com/shurco/gosign/pkg/storage/redis"
)

func TestSignFlow_TwoInOrder(t *testing.T) {
	o := newOffice(t, appWithFiles(t), "ann", "bob")
	mail := o.useMail(t)
	p := o.newPaper(t, o.owner, o.template, true, mailSigner("ann"), mailSigner("bob"))
	ann := mail.One(t, "ann@example.com").Link(t, "/s/")
	bob := o.token(t, o.owner, p, 1) // the sender can pass on the link, but it is not his turn

	waiting := o.signPage(t, bob)
	if waiting.State != "sent" || waiting.Title != "Contract" || waiting.Sender.Organization != "Acme" || waiting.Me.State != "waiting" {
		t.Errorf("before the turn = %+v", waiting)
	}
	if waiting.Me.Name != "" || waiting.Me.Email != "" || waiting.Form != nil || waiting.Answers != nil || waiting.Draft != nil || waiting.Consent.Version != "" {
		t.Errorf("before the turn = %+v, want only the title and the sender", waiting)
	}
	assertAnswer(t, "bob signs first", o.signAnswer(t, bob, "bob", "Bob"), http.StatusConflict, "not_your_turn")
	for _, r := range signRoutes[1:4] {
		o.assertSigner(t, "bob, before his turn", bob, r.method, r.action, r.body, http.StatusConflict, "not_your_turn")
	}

	page := o.signPage(t, ann)
	if page.Me.State != "invited" || page.Me.Name != "Signer ann" || page.Me.Email != "ann@example.com" || !strings.Contains(string(page.Form), `"field-ann"`) || page.Consent.Texts["en"] == "" {
		t.Errorf("page of ann = %+v", page)
	}
	if again := o.signPage(t, ann); again.Me.State != "invited" {
		t.Errorf("state = %s, reading must not open the document: mail scanners do it too", again.Me.State)
	}
	o.assertSigner(t, "open", ann, http.MethodPost, "/open", "", http.StatusOK, "")
	o.assertSigner(t, "draft", ann, http.MethodPut, "/draft", `{"values":{"field-ann":"An"}}`, http.StatusOK, "")
	if page = o.signPage(t, ann); page.Me.State != "opened" || page.Draft["field-ann"] != "An" {
		t.Errorf("after the draft = %+v", page)
	}
	for range 2 { // the first answer of the server may have been lost
		assertAnswer(t, "ann signs", o.signAnswer(t, ann, "ann", "Ann"), http.StatusOK, "")
	}
	o.assertSigner(t, "file before the last signature", ann, http.MethodGet, "/file", "", http.StatusConflict, "file_not_ready")

	if link := mail.One(t, "bob@example.com").Link(t, "/s/"); link != bob {
		t.Errorf("link of the invitation = %q, want the one of the sender", link)
	}
	if page = o.signPage(t, bob); page.Me.State != "invited" || page.Answers["field-ann"] != "Ann" {
		t.Errorf("page of bob = %+v, want the answer of ann", page)
	}
	assertAnswer(t, "bob signs", o.signAnswer(t, bob, "bob", "Bob"), http.StatusOK, "")
	o.runJobs(t)

	for name, token := range map[string]string{"ann": ann, "bob": bob} {
		if page := o.signPage(t, token); page.State != "completed" || page.Me.State != "signed" || page.Me.Name != "Signer "+name || page.Me.Email != "" || page.Form != nil {
			t.Errorf("%s, completed: %+v, want the name and no content", name, page)
		}
		assertQR(t, name, o.signer(t, token, http.MethodGet, "/file", ""), p.ID)
	}
}

// Who tries tokens must not see whether one of them has been right.
func TestSign_UnknownToken(t *testing.T) {
	useDataDir(t)
	o := newOffice(t, newAccessApp(t), "ann")
	p := o.newPaper(t, o.owner, o.template, true, linkSigner("ann", "ann@example.com"))
	replaced := o.token(t, o.owner, p, 0)
	o.assert(t, o.owner, http.MethodPatch, "/v1/documents/"+p.ID+"/signers/"+p.Signers[0].ID, `{"name":"Zoe","email":"zoe@example.com"}`, http.StatusOK, "")

	before := o.data(t, "")
	const want = `{"success":false,"message":"Document not found","code":"not_found"}`
	check := func(token string, r signRoute, body string) {
		t.Helper()
		if got := o.signer(t, token, r.method, r.action, body); got.status != http.StatusNotFound || strings.TrimSpace(got.body) != want {
			t.Errorf("%s %s with %.20q, body %.20q: %d %s, want 404 %s", r.method, r.action, token, body, got.status, got.body, want)
		}
	}
	for _, r := range signRoutes {
		for _, token := range []string{"x", strings.Repeat("A", 43), strings.Repeat("A", 2000), replaced, replaced + "A", p.ID, p.Signers[0].ID} {
			check(token, r, r.body)
		}
		if r.body == "" {
			continue
		}
		for _, body := range []string{"{", "[]", `{"values":1,"name":1,"reason":1}`, strings.Repeat(" ", 6<<20+1)} {
			check(replaced, r, body)
		}
	}
	o.assertUnchanged(t, "unknown tokens", "", before)
}

// Every code of an error that a signer or a sender can get while people sign.
func TestSign_ErrorCodes(t *testing.T) {
	useDataDir(t)
	o := newOffice(t, newAccessApp(t), "ann", "bob")
	send := func() (p paper, ann, bob string) {
		t.Helper()
		p = o.newPaper(t, o.owner, o.template, true, linkSigner("ann", "ann@example.com"), linkSigner("bob", ""))
		return p, o.token(t, o.owner, p, 0), o.token(t, o.owner, p, 1)
	}
	open := func(step, token string, status int, code string) {
		t.Helper()
		o.assertSigner(t, step, token, http.MethodPost, "/open", "", status, code)
	}

	p, ann, bob := send()
	open("unknown", "x", http.StatusNotFound, "not_found")
	open("too early", bob, http.StatusConflict, "not_your_turn")
	o.assertSigner(t, "name and address of the sender", ann, http.MethodPost, "/identify", `{"name":"Zoe","email":"zoe@example.com"}`, http.StatusConflict, "already_identified")
	o.assertSigner(t, "no JSON", ann, http.MethodPost, "/decline", `{`, http.StatusBadRequest, "validation_failed")
	o.assertSigner(t, "no answers", ann, http.MethodPut, "/draft", "", http.StatusBadRequest, "validation_failed")
	o.assertSigner(t, "unknown consent", ann, http.MethodPost, "/complete", signRoutes[4].body, http.StatusUnprocessableEntity, "consent_required")
	wrong := o.signAnswer(t, ann, "bob", "not the field of ann")
	assertAnswer(t, "no answer", wrong, http.StatusUnprocessableEntity, "fields_invalid")
	var faults struct {
		Fields map[string]string `json:"fields"`
	}
	if err := json.Unmarshal(wrong.Data, &faults); err != nil || !slices.Equal(slices.Collect(maps.Keys(faults.Fields)), []string{"field-ann"}) {
		t.Errorf("data.fields = %s, want field-ann", wrong.Data)
	}

	assertAnswer(t, "ann signs", o.signAnswer(t, ann, "ann", "Ann"), http.StatusOK, "")
	open("signed", ann, http.StatusConflict, "already_signed")
	assertAnswer(t, "other answers", o.signAnswer(t, ann, "ann", "Anna"), http.StatusConflict, "already_signed")
	o.assertSigner(t, "not finished", ann, http.MethodGet, "/file", "", http.StatusConflict, "file_not_ready")
	o.assertSigner(t, "wrong address", bob, http.MethodPost, "/identify", `{"name":"Bob","email":"bob"}`, http.StatusBadRequest, "validation_failed")
	assertAnswer(t, "bob signs", o.signAnswer(t, bob, "bob", "Bob"), http.StatusOK, "")
	open("everybody has signed", ann, http.StatusConflict, "completed")

	for code, end := range map[string]func(p paper, ann string){
		"declined": func(_ paper, ann string) {
			o.assertSigner(t, "decline without a reason", ann, http.MethodPost, "/decline", "", http.StatusOK, "")
		},
		"voided": func(p paper, _ string) {
			o.assert(t, o.owner, http.MethodPost, "/v1/documents/"+p.ID+"/void", `{"reason":"mistake"}`, http.StatusOK, "")
		},
		"expired": func(p paper, _ string) {
			o.exec(t, `UPDATE document SET expires_at = now() - interval '1 hour' WHERE id = $1`, p.ID)
		},
	} {
		p, ann, bob := send()
		end(p, ann)
		status := map[string]int{"declined": http.StatusConflict, "voided": http.StatusGone, "expired": http.StatusGone}[code]
		for name, token := range map[string]string{"ann": ann, "bob": bob} {
			for _, r := range signRoutes[1:6] {
				o.assertSigner(t, code+", "+name+" "+r.action, token, r.method, r.action, r.body, status, code)
			}
			o.assertSigner(t, code+", "+name+" /document", token, http.MethodGet, "/document", "", status, code)
			o.assertSigner(t, code+", "+name+" /file", token, http.MethodGet, "/file", "", http.StatusConflict, "file_not_ready")
			if page := o.signPage(t, token); page.State != code || page.Form != nil {
				t.Errorf("%s: page = %+v, want the state and no content", code, page)
			}
		}
	}

	byMail := `{"template_id":"` + o.template + `","send":true,"signers":[` + mailSigner("ann") + `,` + mailSigner("bob") + `]}`
	o.assert(t, o.owner, http.MethodPost, "/v1/documents", byMail, http.StatusServiceUnavailable, "email_not_configured")
	o.useMail(t).Run(t)
	p = o.newPaper(t, o.owner, o.template, true, mailSigner("ann"), mailSigner("bob"))
	o.assert(t, o.owner, http.MethodPost, "/v1/documents/"+p.ID+"/remind", "", http.StatusTooManyRequests, "too_soon")
}

// The page of the signer promises the finished PDF by email only if the server can send it.
func TestSignView_MailReady(t *testing.T) {
	useDataDir(t)
	o := newOffice(t, newAccessApp(t), "ann")
	token := o.token(t, o.owner, o.newPaper(t, o.owner, o.template, true, linkSigner("ann", "ann@example.com")), 0)
	ready := func() bool {
		var page struct {
			MailReady bool `json:"mail_ready"`
		}
		got := o.signer(t, token, http.MethodGet, "", "")
		if err := json.Unmarshal(got.Data, &page); err != nil {
			t.Fatalf("page: %d %s", got.status, got.body)
		}
		return page.MailReady
	}
	if ready() {
		t.Error("mail_ready without a mail server")
	}
	o.useMail(t)
	if !ready() {
		t.Error("no mail_ready with a mail server")
	}
}

func TestSign_BodyLimit(t *testing.T) {
	useDataDir(t)
	o := newOffice(t, newAccessApp(t), "ann")
	token := o.token(t, o.owner, o.newPaper(t, o.owner, o.template, true, linkSigner("ann", "")), 0)
	before := o.data(t, "")

	large := `{"values":{"field-ann":"` + strings.Repeat("a", 6<<20) + `"}}`
	o.assertSigner(t, "over 6 MB", token, http.MethodPut, "/draft", large, http.StatusRequestEntityTooLarge, "validation_failed")
	var packed bytes.Buffer
	w := gzip.NewWriter(&packed)
	if _, err := w.Write([]byte(large)); err != nil {
		t.Fatal(err)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	// Refused before the routes, so without the headers of the signer pages: nothing is read, and a 415 is not cached.
	got := o.send(t, auth{}, http.MethodPut, "/v1/sign/"+token+"/draft", packed.String(), "Content-Encoding", "gzip")
	assertAnswer(t, "over 6 MB, compressed", got, http.StatusUnsupportedMediaType, "validation_failed")
	answers := `{"values":{"field-ann":"` + strings.Repeat("a", 5<<20) + `"}}`
	o.assertSigner(t, "answers over 5 MB", token, http.MethodPut, "/draft", answers, http.StatusUnprocessableEntity, "fields_invalid")
	o.assertUnchanged(t, "large requests", "", before)
}

func TestSign_RateLimitIsPrivate(t *testing.T) {
	app := limitApp(t)
	if err := redis.Conn.Set("rate:signer:0.0.0.0/32", 60, time.Minute); err != nil {
		t.Fatal(err)
	}
	app.assertSigner(t, "over the limit", "x", http.MethodGet, "", "", http.StatusTooManyRequests, "rate_limited")
}

// places is a worker that knows where every address is.
type places struct {
	workerv1.WorkerServiceClient
	asked int
}

func (p *places) LookupIP(context.Context, *workerv1.LookupIPRequest, ...grpc.CallOption) (*workerv1.LookupIPResponse, error) {
	p.asked++
	return &workerv1.LookupIPResponse{Found: true, City: "Paris", Country: "France", Full: "Paris, France"}, nil
}

func TestSign_Location(t *testing.T) {
	useDataDir(t)
	d, worker := testDeps(t), &places{}
	d.worker = worker
	o := newOffice(t, accessApp{App: newApp(d), pool: d.pool}, "ann")

	for _, action := range []string{"/complete", "/decline"} {
		o.assertSigner(t, "unknown token", "x", http.MethodPost, action, `{"values":{}}`, http.StatusNotFound, "not_found")
	}
	if worker.asked != 0 {
		t.Errorf("the worker was asked %d times for unknown tokens", worker.asked)
	}
	for action, finish := range map[string]func(token string) answer{
		"sign":    func(token string) answer { return o.signAnswer(t, token, "ann", "Ann") },
		"decline": func(token string) answer { return o.signer(t, token, http.MethodPost, "/decline", `{"reason":"no"}`) },
	} {
		p := o.newPaper(t, o.owner, o.template, true, linkSigner("ann", ""))
		assertAnswer(t, action, finish(o.token(t, o.owner, p, 0)), http.StatusOK, "")
		var location string
		if err := o.pool.QueryRow(t.Context(), `SELECT location FROM signer WHERE document_id = $1`, p.ID).Scan(&location); err != nil || location != "Paris, France" {
			t.Errorf("%s: location = %q, %v", action, location, err)
		}
	}
}

// Anybody can choose the Host of a request, but the links in the emails lead to the web app.
func TestNotify_HostHeaderIgnored(t *testing.T) {
	useDataDir(t)
	o := newOffice(t, newAccessApp(t), "ann")
	mail := o.useMail(t)
	forged := []string{"Host", "evil.example", "X-Forwarded-Host", "evil.example"}
	check := func(to, token string) {
		t.Helper()
		email := mail.One(t, to)
		if link := email.Link(t, "/s/"); token != "" && link != token {
			t.Errorf("%s: link = %q, want %q", to, link, token)
		}
		if strings.Contains(email.Text+email.HTML, "evil.example") {
			t.Errorf("%s: email = %s, want no address of the request", to, email.HTML)
		}
	}

	body := `{"template_id":"` + o.template + `","send":true,"signers":[` + mailSigner("ann") + `]}`
	assertAnswer(t, "send", o.send(t, o.owner, http.MethodPost, "/v1/documents", body, forged...), http.StatusCreated, "")
	check("ann@example.com", "")

	token := o.token(t, o.owner, o.newPaper(t, o.owner, o.template, true, linkSigner("ann", "")), 0)
	got := o.signer(t, token, http.MethodPost, "/identify", `{"name":"Zoe","email":"zoe@example.com"}`, forged...)
	assertAnswer(t, "identify", got, http.StatusOK, "")
	check("zoe@example.com", token) // one email: the route adds none to the one of the service
	if page := o.signPage(t, token); page.Me.Name != "Zoe" || page.Me.Email != "zoe@example.com" {
		t.Errorf("signer = %+v", page.Me)
	}
}

// TestRoutes_LogHidesSecrets sends tokens that do not exist. A real one goes further, down to an
// error of the server, which has a line of its own.
func TestRequestLog_MasksToken(t *testing.T) {
	useDataDir(t)
	log := testutil.CaptureLog(t)
	o := newOffice(t, newAccessApp(t), "ann")
	token := o.token(t, o.owner, o.newPaper(t, o.owner, o.template, true, linkSigner("ann", "")), 0)

	requests := func() {
		for _, r := range signRoutes {
			o.signer(t, token, r.method, r.action, r.body)
		}
		for _, path := range []string{"/embed/" + token, "/embed/" + token + "/config", "/v1/public/sign/" + token} {
			o.send(t, auth{}, http.MethodGet, path, "")
		}
	}
	requests()
	o.exec(t, `ALTER TABLE signer RENAME TO gone`)
	requests()

	got := log.String()
	if strings.Contains(got, token) {
		t.Errorf("log = %s, want no token", got)
	}
	for _, want := range []string{`"path":"/v1/sign/***/complete"`, `"path":"/embed/***"`, "unhandled request error"} {
		if !strings.Contains(got, want) {
			t.Errorf("log = %s, want %s", got, want)
		}
	}
}
