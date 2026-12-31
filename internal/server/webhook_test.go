package server

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/shurco/gosign/internal/config"
	"github.com/shurco/gosign/internal/signing"
	"github.com/shurco/gosign/internal/testutil"
)

// The event is in the database before the signer gets the answer, and a worker that starts later
// delivers it, also after another one has died with it.
func TestWebhook_SurvivesRestart(t *testing.T) {
	receiver, app := useReceiver(t), newAccessApp(t)
	app.addWebhook(t, testutil.User1.OrganizationID, receiver.URL+"/a")
	document := app.finishDocument(t)
	receiver.assertPaths(t, "without a worker")

	app.runWebhooks(t, 0)
	first := receiver.one(t)
	var body struct {
		ID, Type  string
		Timestamp time.Time
		Data      map[string]string
	}
	if err := json.Unmarshal([]byte(first.Body), &body); err != nil {
		t.Fatalf("body %s: %v", first.Body, err)
	}
	if body.Type != signing.EventDocumentCompleted || body.Data["document_id"] != document || body.Timestamp.IsZero() || body.ID == "" || body.ID != first.ID {
		t.Errorf("delivery = %+v, want the event of %s with one id in the body and the header", first, document)
	}

	app.exec(t, `UPDATE job SET status = 'running', locked_until = now() - interval '1 second', finished_at = NULL WHERE kind = 'webhook.deliver'`)
	app.runWebhooks(t, 0)
	if second := receiver.one(t); second != first {
		t.Errorf("after the restart: %+v, want the same as before: %+v", second, first)
	}
}

// The event and the change are one: without the first there is no second.
func TestWebhook_SameTransaction(t *testing.T) {
	app := newAccessApp(t)
	app.useMail(t)
	user := as(t, testutil.User1, "")
	template := app.newSignable(t, user)
	draft := app.newPaper(t, user, template, false, mailSigner("first"))
	doc := app.newDocument(t, user, template, 1)
	app.exec(t, `ALTER TABLE job ADD CONSTRAINT refuse CHECK (kind <> 'webhook.event') NOT VALID`)
	before := app.documentData(t)

	if got := app.send(t, user, http.MethodPost, "/v1/documents/"+draft.ID+"/send", ""); got.status != http.StatusInternalServerError {
		t.Errorf("send: %d %s, want 500", got.status, got.body)
	}
	if got := app.sign(t, doc.Links[0].Slug, "complete"); got.status != http.StatusInternalServerError {
		t.Errorf("complete: %d %s, want 500", got.status, got.body)
	}
	if app.documentData(t) != before {
		t.Error("the document changed without the event")
	}
}

// A broken receiver gets its delivery again, and the others get theirs once, also if the job of the
// event runs twice.
func TestWebhook_OneDeliveryPerHook(t *testing.T) {
	receiver, app := useReceiver(t), newAccessApp(t)
	org := testutil.User1.OrganizationID
	app.addWebhook(t, org, receiver.URL+"/all", "*")
	app.addWebhook(t, org, receiver.URL+"/broken", signing.EventDocumentDeclined, signing.EventDocumentCompleted)
	app.addWebhook(t, org, receiver.URL+"/other", signing.EventDocumentDeclined)
	receiver.answer("/broken", http.StatusInternalServerError)
	app.finishDocument(t)

	app.runWebhooks(t, 0)
	receiver.assertPaths(t, "first round", "/all", "/all", "/all", "/all", "/all", "/all", "/broken") // created, sent, opened, signed, completed and sealed
	app.exec(t, `UPDATE job SET status = 'queued', attempts = 0, finished_at = NULL WHERE kind = 'webhook.event'`)
	app.runWebhooks(t, 0)
	receiver.assertPaths(t, "event again")
	app.runWebhooks(t, time.Minute)
	receiver.assertPaths(t, "a minute later", "/broken")
}

func TestWebhook_RetrySameBody(t *testing.T) {
	receiver, app := useReceiver(t), newAccessApp(t)
	hook := app.addWebhook(t, testutil.User1.OrganizationID, receiver.URL+"/a")
	receiver.answer("/a", http.StatusServiceUnavailable)
	app.finishDocument(t)

	app.runWebhooks(t, 0)
	first := receiver.one(t)
	if s := app.deliveryState(t, hook); s.Status != "queued" || s.Attempts != 1 || s.Failures != 0 {
		t.Errorf("after a failure: %+v, want it to wait, and no failure counted", s)
	}
	receiver.answer("/a", http.StatusNoContent)
	app.runWebhooks(t, time.Minute)
	if second := receiver.one(t); second != first {
		t.Errorf("second attempt = %+v, want the same bytes, id and signature as %+v", second, first)
	}
	if s := app.deliveryState(t, hook); s.Status != "done" {
		t.Errorf("after 204: %+v, want done", s)
	}

	mac := hmac.New(sha256.New, []byte(hookSecret))
	mac.Write([]byte(first.Body))
	if want := hex.EncodeToString(mac.Sum(nil)); first.Signature != want {
		t.Errorf("signature = %s, want %s", first.Signature, want)
	}
}

// What an answer means for the delivery and for the webhook.
func TestWebhook_Answers(t *testing.T) {
	for name, tt := range map[string]struct {
		answer, attempts, failures int // before the attempt
		want                       deliveryState
		text                       string
	}{
		"500":                  {500, 0, 0, deliveryState{Status: "queued", Attempts: 1, Enabled: true}, "answered 500"},
		"404":                  {404, 0, 0, deliveryState{Status: "queued", Attempts: 1, Enabled: true}, "answered 404"},
		"redirect":             {302, 0, 0, deliveryState{Status: "dead", Attempts: 1, Failures: 1, Enabled: true}, "answered 302"},
		"gone":                 {410, 0, 0, deliveryState{Status: "dead", Attempts: 1, Failures: 1}, "answered 410"},
		"last attempt":         {500, 6, 3, deliveryState{Status: "dead", Attempts: 7, Failures: 4, Enabled: true}, "answered 500"},
		"tenth dead delivery":  {500, 6, 9, deliveryState{Status: "dead", Attempts: 7, Failures: 10}, "answered 500"},
		"success after others": {200, 6, 9, deliveryState{Status: "done", Attempts: 7, Enabled: true}, ""},
	} {
		t.Run(name, func(t *testing.T) {
			receiver, app := useReceiver(t), newAccessApp(t)
			log := testutil.CaptureLog(t)
			hook := app.addWebhook(t, testutil.User1.OrganizationID, receiver.URL+"/token-in-the-path")
			app.finishDocument(t)
			app.runJobs(t) // the event and the file only
			app.exec(t, `UPDATE job SET attempts = $1 WHERE kind = 'webhook.deliver'`, tt.attempts)
			app.exec(t, `UPDATE webhook SET failure_count = $1`, tt.failures)
			receiver.answer("/token-in-the-path", tt.answer)

			app.runJobs(t)
			receiver.assertPaths(t, name, "/token-in-the-path")
			got := app.deliveryState(t, hook)
			if !strings.Contains(got.LastError, tt.text) {
				t.Errorf("last error = %q, want %q", got.LastError, tt.text)
			}
			for _, secret := range []string{"words of the receiver", "token-in-the-path", hookSecret} {
				if strings.Contains(got.LastError, secret) || strings.Contains(log.String(), secret) {
					t.Errorf("%q is in the error %q or in the log %s", secret, got.LastError, log)
				}
			}
			if tt.text == "" {
				tt.want.LastError = got.LastError // of an earlier attempt
			}
			got.LastError = tt.want.LastError
			if got != tt.want {
				t.Errorf("delivery = %+v, want %+v", got, tt.want)
			}
		})
	}
}

func TestWebhook_NoConnection(t *testing.T) {
	receiver, app := useReceiver(t), newAccessApp(t)
	receiver.Close()
	closed := app.addWebhook(t, testutil.User1.OrganizationID, receiver.URL+"/a")
	unknown := app.addWebhook(t, testutil.User1.OrganizationID, "https://unknown.example/a")
	app.finishDocument(t)
	app.runWebhooks(t, 0)

	for id, want := range map[string]string{
		closed:  "webhook " + closed + ": 127.0.0.1: the connection failed",
		unknown: "webhook " + unknown + ": unknown.example: the name of the host cannot be resolved",
	} {
		if s := app.deliveryState(t, id); s.Status != "queued" || s.LastError != want {
			t.Errorf("delivery = %+v, want it to wait with %q", s, want)
		}
	}
}

// Only the answer to the creation has the secret. An empty one is replaced: a signature without a
// secret proves nothing.
func TestWebhook_SecretNeverListed(t *testing.T) {
	app := newAccessApp(t)
	log := testutil.CaptureLog(t)
	owner := as(t, testutil.User1, "")
	const path = "/v1/settings/webhooks"

	var secrets []string
	for _, chosen := range []string{"", "", hookSecret} {
		created := app.send(t, owner, http.MethodPost, path, `{"url":"https://hook.example","events":["document.created"],"secret":"`+chosen+`"}`)
		var hook struct {
			ID, Secret string
			SecretSet  bool `json:"secret_set"`
		}
		if err := json.Unmarshal(created.Data, &hook); err != nil || created.status != http.StatusCreated {
			t.Fatalf("create: %d %s", created.status, created.body)
		}
		if len(hook.Secret) < 16 || !hook.SecretSet || chosen != "" && hook.Secret != chosen || slices.Contains(secrets, hook.Secret) {
			t.Errorf("create with the secret %q: %s, want this or a new one", chosen, created.body)
		}
		secrets = append(secrets, hook.Secret)

		for _, r := range []settingsRequest{
			{http.MethodGet, path, ""}, // more requests would reach the limit of ten in a minute
			{http.MethodPut, path + "/" + hook.ID, `{"url":"https://hook.example","events":["*"]}`},
		} {
			got := app.send(t, owner, r.method, r.path, r.body)
			if got.status != http.StatusOK || strings.Contains(got.body, hook.Secret) || !strings.Contains(got.body, `"secret_set":true`) {
				t.Errorf("%s %s: %d %s, want secret_set and no secret", r.method, r.path, got.status, got.body)
			}
		}
	}

	app.finishDocument(t)
	app.runWebhooks(t, 0)
	queue := app.data(t, "")["job"]
	for _, secret := range secrets {
		if strings.Contains(queue, secret) || strings.Contains(log.String(), secret) {
			t.Error("a secret is in the queue or in the log")
		}
	}
}

// The state counts at the moment of the sending.
func TestWebhook_DisabledSkips(t *testing.T) {
	for name, change := range map[string]string{
		"disabled": `UPDATE webhook SET enabled = false`,
		"deleted":  `DELETE FROM webhook`,
		"archived": `UPDATE organization SET archived_at = now()`,
	} {
		t.Run(name, func(t *testing.T) {
			receiver, app := useReceiver(t), newAccessApp(t)
			app.addWebhook(t, testutil.User1.OrganizationID, receiver.URL+"/a")
			app.finishDocument(t)
			app.runJobs(t) // the event and the file only
			app.exec(t, change)
			app.runWebhooks(t, 0)

			receiver.assertPaths(t, name)
			var status string
			if err := app.pool.QueryRow(t.Context(), `SELECT status FROM job WHERE kind = 'webhook.deliver'`).Scan(&status); err != nil || status != "done" {
				t.Errorf("delivery: %q, %v, want done", status, err)
			}
		})
	}
}

func TestWebhook_OtherOrgNotNotified(t *testing.T) {
	receiver, app := useReceiver(t), newAccessApp(t)
	app.addWebhook(t, testutil.User1.OrganizationID, receiver.URL+"/own")
	app.addWebhook(t, testutil.User2.OrganizationID, receiver.URL+"/foreign")
	app.finishDocument(t)
	app.runWebhooks(t, 0)
	receiver.assertPaths(t, "completed", "/own")
}

// A name that leads into the network ends the delivery at once, and the error does not tell where to.
func TestWebhook_PrivateAddress(t *testing.T) {
	receiver, app := useReceiver(t), newAccessApp(t)
	config.Data().AllowedPrivateNets = nil
	testutil.UseDNS(t, map[string][]string{"hook.example": {"127.0.0.1"}})
	hook := app.addWebhook(t, testutil.User1.OrganizationID, strings.Replace(receiver.URL, "127.0.0.1", "hook.example", 1)+"/a")
	app.finishDocument(t)
	app.runWebhooks(t, 0)

	receiver.assertPaths(t, "private address")
	want := deliveryState{Status: "dead", LastError: "webhook " + hook + ": hook.example: forbidden address", Attempts: 1, Failures: 1, Enabled: true}
	if got := app.deliveryState(t, hook); got != want {
		t.Errorf("delivery = %+v, want %+v", got, want)
	}
}

// The administrator has to enter the secret again. The receiver has done nothing wrong, and the other
// webhooks work.
func TestWebhook_UnreadableSecret(t *testing.T) {
	receiver, app := useReceiver(t), newAccessApp(t)
	hook := app.addWebhook(t, testutil.User1.OrganizationID, receiver.URL+"/a")
	app.addWebhook(t, testutil.User1.OrganizationID, receiver.URL+"/b")
	app.exec(t, `UPDATE webhook SET secret = 'old-plain-text' WHERE id = $1`, hook)
	app.finishDocument(t)
	app.runWebhooks(t, 0)

	receiver.assertPaths(t, "one secret is broken", "/b")
	if s := app.deliveryState(t, hook); s.Status != "dead" || s.Attempts != 1 || s.Failures != 0 || strings.Contains(s.LastError, "old-plain-text") {
		t.Errorf("delivery = %+v, want it dead at once, without a counted failure and without the secret", s)
	}
}
