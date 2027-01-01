package server

import (
	"encoding/json"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/shurco/firmisto/internal/config"
	"github.com/shurco/firmisto/internal/models"
	"github.com/shurco/firmisto/internal/queries"
	"github.com/shurco/firmisto/internal/signing"
	"github.com/shurco/firmisto/internal/testutil"
)

// The event is in the database before the signer gets the answer, and a worker that starts later
// delivers it once, also if another one has died with its job.
func TestDeliver_WorkerRestartDeliversOnce(t *testing.T) {
	receiver, app := useReceiver(t), newAccessApp(t)
	app.addWebhook(t, testutil.User1.OrganizationID, receiver.URL+"/a")
	document := app.finishDocument(t)
	receiver.assertPaths(t, "without a worker")

	app.runWebhooks(t, 0)
	first := receiver.one(t)
	first.assertSigned(t)
	var body struct {
		ID, Type  string
		Timestamp time.Time
		Data      struct {
			DocumentID string `json:"document_id"`
			Seq        int
		}
	}
	if err := json.Unmarshal([]byte(first.Body), &body); err != nil {
		t.Fatalf("body %s: %v", first.Body, err)
	}
	if body.Type != signing.EventDocumentCompleted || body.Data.DocumentID != document || body.Data.Seq == 0 || body.Timestamp.IsZero() || body.ID == "" || body.ID != first.ID {
		t.Errorf("delivery = %+v, want the event of %s with one id in the body and the header", first, document)
	}

	// A job whose worker died after it has saved the try runs again and sends nothing.
	app.exec(t, `UPDATE job SET status = 'running', locked_until = now() - interval '1 second', finished_at = NULL WHERE kind = 'webhook.deliver'`)
	app.runWebhooks(t, 0)
	receiver.assertPaths(t, "after the restart")
}

// The event and the change are one: without the first there is no second, and a change that is rolled
// back sends nothing.
func TestPublish_RollbackSendsNothing(t *testing.T) {
	receiver, app := useReceiver(t), newAccessApp(t)
	app.addWebhook(t, testutil.User1.OrganizationID, receiver.URL+"/a") // for document.completed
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
	app.runWebhooks(t, 0)
	receiver.assertPaths(t, "after the rollback")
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
	if s := app.deliveryState(t, hook); s.State != "pending" || s.Tries != 1 || s.Failures != 0 {
		t.Errorf("after a failure: %+v, want it to wait, and no failure counted", s)
	}
	receiver.answer("/a", http.StatusNoContent)
	app.runWebhooks(t, time.Minute)
	second := receiver.one(t)
	if second.ID != first.ID || second.Body != first.Body {
		t.Errorf("second try = %+v, want the id and the bytes of %+v", second, first)
	}
	first.assertSigned(t)
	second.assertSigned(t)
	if s := app.deliveryState(t, hook); s.State != "delivered" || s.Tries != 2 {
		t.Errorf("after 204: %+v, want delivered", s)
	}
}

// Only the answer to the creation has the secret. An empty one is replaced: a signature without a
// secret proves nothing.
func TestWebhook_SecretNotListed(t *testing.T) {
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
		made := chosen == "" && strings.HasPrefix(hook.Secret, "whsec_")
		if !made && hook.Secret != chosen || !hook.SecretSet || slices.Contains(secrets, hook.Secret) {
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
	data := app.data(t, "")
	for _, secret := range secrets {
		if strings.Contains(data["job"]+data["webhook_delivery"], secret) || strings.Contains(log.String(), secret) {
			t.Error("a secret is in the queue, in the log of the deliveries or in the log of the server")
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
			var status, state string
			err := app.pool.QueryRow(t.Context(), `
				SELECT status, COALESCE((SELECT state FROM webhook_delivery), 'deleted') FROM job WHERE kind = 'webhook.deliver'
			`).Scan(&status, &state)
			want := map[bool]string{true: "deleted", false: "failed"}[name == "deleted"]
			if err != nil || status != "done" || state != want {
				t.Errorf("delivery: job %q, state %q, %v, want done and %s", status, state, err, want)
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

// A name that leads into the network gets nothing, and the error does not tell where to.
func TestWebhook_PrivateAddress(t *testing.T) {
	receiver, app := useReceiver(t), newAccessApp(t)
	config.Data().AllowedPrivateNets = nil
	testutil.UseDNS(t, map[string][]string{"hook.example": {"127.0.0.1"}})
	hook := app.addWebhook(t, testutil.User1.OrganizationID, strings.Replace(receiver.URL, "127.0.0.1", "hook.example", 1)+"/a")
	app.finishDocument(t)
	app.runWebhooks(t, 0)

	receiver.assertPaths(t, "private address")
	want := deliveryState{State: "pending", LastError: "forbidden address", Tries: 1, Enabled: true}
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
	want := deliveryState{State: "pending", Enabled: true}
	if s := app.deliveryState(t, hook); s != want {
		t.Errorf("delivery = %+v, want %+v, so that the event is not lost", s, want)
	}
	// The administrator of the server sees the job, without the secret.
	var jobID, jobError string
	err := app.pool.QueryRow(t.Context(), `SELECT id, last_error FROM job WHERE kind = 'webhook.deliver' AND status = 'dead'`).Scan(&jobID, &jobError)
	if err != nil || strings.Contains(jobError, "old-plain-text") {
		t.Fatalf("dead job: %q, %v", jobError, err)
	}

	// With the secret entered again, the job that is run again sends the event.
	q := queries.NewWebhookQueries(app.pool)
	entered := &models.Webhook{ID: hook, URL: receiver.URL + "/a", Events: []string{signing.EventDocumentCompleted}, Secret: hookSecret, Enabled: true}
	if err := q.UpdateWebhook(t.Context(), testutil.User1.OrganizationID, entered); err != nil {
		t.Fatalf("enter the secret: %v", err)
	}
	if err := queries.NewJobQueries(app.pool).ReviveJob(t.Context(), jobID, time.Now()); err != nil {
		t.Fatalf("retry the job: %v", err)
	}
	app.runWebhooks(t, 0)
	receiver.assertPaths(t, "after the retry", "/a")
	if s := app.deliveryState(t, hook); s.State != "delivered" {
		t.Errorf("delivery = %+v, want delivered", s)
	}
}
