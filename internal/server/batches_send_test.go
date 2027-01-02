package server

import (
	"encoding/json"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/shurco/firmisto/internal/batch"
	"github.com/shurco/firmisto/internal/jobs"
	"github.com/shurco/firmisto/internal/models"
	"github.com/shurco/firmisto/internal/signing"
	"github.com/shurco/firmisto/internal/testutil"
	"github.com/shurco/firmisto/internal/testutil/mailbox"
)

func TestBatch_Send(t *testing.T) {
	app := newAccessApp(t)
	m, user := app.useMail(t), as(t, testutil.User1, "")
	org := testutil.User1.OrganizationID
	b := app.checked(t, user, twoPeople)
	documents := app.count(t, "document", org)

	b = bulkFrom(t, app.send(t, user, http.MethodPost, "/v1/batches/"+b.ID+"/start", ""), http.StatusOK)
	if b.State != "running" || b.Counts.Ready != 2 {
		t.Fatalf("started: %+v", b)
	}
	app.assert(t, user, http.MethodPost, "/v1/batches/"+b.ID+"/start", "", http.StatusConflict, "batch_state")
	app.assert(t, user, http.MethodPut, "/v1/batches/"+b.ID+"/mapping", contractColumns, http.StatusConflict, "batch_state")
	m.Run(t) // the rows
	if mails := m.Run(t); len(mails) != 2 {
		t.Errorf("emails %+v, want one to each", mails)
	}

	b = app.bulk(t, user, b.ID)
	if b.State != "done" || b.Counts.Sent != 2 || app.count(t, "document", org) != documents+2 {
		t.Fatalf("done: %+v, %d documents more", b, app.count(t, "document", org)-documents)
	}
	rows, _ := app.bulkRows(t, user, b.ID, "")
	paper := app.paper(t, user, rows[0].DocumentID)
	if len(paper.Signers) != 1 {
		t.Errorf("document of the first row: %+v", paper)
	}
	app.assert(t, user, http.MethodPost, "/v1/batches/"+b.ID+"/cancel", "", http.StatusConflict, "batch_state")
}

func TestBatch_RestartNoDuplicates(t *testing.T) {
	app := newAccessApp(t)
	app.useMail(t)
	user := as(t, testutil.User1, "")
	org := testutil.User1.OrganizationID
	b := app.checked(t, user, twoPeople)
	documents := app.count(t, "document", org)
	bulkFrom(t, app.send(t, user, http.MethodPost, "/v1/batches/"+b.ID+"/start", ""), http.StatusOK)
	app.runJobs(t)

	again := `UPDATE job SET status = 'queued', run_at = now(), finished_at = NULL WHERE kind = 'batch.row' AND payload->>'batch_id' = $1`
	// A job that runs again after its row is done.
	app.exec(t, again, b.ID)
	app.runJobs(t)
	// And one whose row looks as if nothing had happened: the id of the document was chosen with the row.
	app.exec(t, `UPDATE batch_row SET state = 'ready' WHERE batch_id = $1`, b.ID)
	app.exec(t, again, b.ID)
	app.runJobs(t)

	if got := app.count(t, "document", org); got != documents+2 {
		t.Errorf("%d documents, want 2", got-documents)
	}
	if b = app.bulk(t, user, b.ID); b.Counts.Sent != 2 {
		t.Errorf("%+v", b)
	}
}

func TestBatch_CancelMidway(t *testing.T) {
	app := newAccessApp(t)
	app.useMail(t)
	user := as(t, testutil.User1, "")
	org := testutil.User1.OrganizationID
	b := app.checked(t, user, twoPeople+"Carl,carl@example.com,Cook\n")
	documents := app.count(t, "document", org)
	bulkFrom(t, app.send(t, user, http.MethodPost, "/v1/batches/"+b.ID+"/start", ""), http.StatusOK)

	service := batch.New(app.pool, signing.New(app.pool, signing.Options{AppURL: mailbox.AppURL}))
	if err := service.SendRow(t.Context(), jobs.BatchRow{OrgID: org, BatchID: b.ID, Row: 2}, false); err != nil {
		t.Fatalf("send the first row: %v", err)
	}
	b = bulkFrom(t, app.send(t, user, http.MethodPost, "/v1/batches/"+b.ID+"/cancel", ""), http.StatusOK)
	app.runJobs(t) // the jobs of the other rows

	if b.State != "cancelled" || b.Counts.Sent != 1 || b.Counts.Cancelled != 2 || app.count(t, "document", org) != documents+1 {
		t.Errorf("%+v, %d documents", b, app.count(t, "document", org)-documents)
	}
	app.assert(t, user, http.MethodPost, "/v1/batches/"+b.ID+"/cancel", "", http.StatusConflict, "batch_state")
	app.assert(t, user, http.MethodPost, "/v1/batches/"+b.ID+"/start", "", http.StatusConflict, "batch_state")
}

// A row job holds the batch, so a cancel waits until the row in flight is done.
func TestBatch_CancelWaitsForRow(t *testing.T) {
	app := newAccessApp(t)
	app.useMail(t)
	user := as(t, testutil.User1, "")
	b := app.checked(t, user, twoPeople)
	bulkFrom(t, app.send(t, user, http.MethodPost, "/v1/batches/"+b.ID+"/start", ""), http.StatusOK)

	tx, err := app.pool.Begin(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(t.Context()) }()
	// The lock of a row job.
	if _, err := tx.Exec(t.Context(), `SELECT 1 FROM batch WHERE id = $1 FOR SHARE`, b.ID); err != nil {
		t.Fatal(err)
	}
	cancelled := make(chan answer, 1)
	go func() { cancelled <- app.send(t, user, http.MethodPost, "/v1/batches/"+b.ID+"/cancel", "") }()

	select {
	case got := <-cancelled:
		t.Fatalf("cancel did not wait: %d %s", got.status, got.body)
	case <-time.After(500 * time.Millisecond):
	}
	if err := tx.Commit(t.Context()); err != nil {
		t.Fatal(err)
	}
	bulkFrom(t, <-cancelled, http.StatusOK)
}

func TestBatch_RowRefused(t *testing.T) {
	app := newAccessApp(t)
	app.useMail(t)
	user := as(t, testutil.User1, "")
	b := app.checked(t, user, twoPeople)
	// The deadline passes between the check and the sending.
	app.exec(t, `UPDATE batch SET options = '{"expires_at":"2000-01-01T00:00:00Z"}' WHERE id = $1`, b.ID)
	bulkFrom(t, app.send(t, user, http.MethodPost, "/v1/batches/"+b.ID+"/start", ""), http.StatusOK)
	app.runJobs(t)

	if b = app.bulk(t, user, b.ID); b.State != "done" || b.Counts.Failed != 2 {
		t.Fatalf("%+v", b)
	}
	rows, _ := app.bulkRows(t, user, b.ID, "?state=failed")
	if len(rows) != 2 || len(rows[0].Errors) != 1 || rows[0].Errors[0].Code != "send_failed" || rows[0].DocumentID != "" {
		t.Errorf("failed rows %+v", rows)
	}
}

func TestBatch_Terms(t *testing.T) {
	app := newAccessApp(t)
	app.useMail(t)
	user := as(t, testutil.User1, "")
	app.assert(t, user, http.MethodPut, "/v1/settings/documents", `{"expire_days":10,"reminder_days":[2]}`, http.StatusOK, "")

	// terms sends a batch with the options and returns those of its first document.
	terms := func(options string) (days float64, reminders []int) {
		b := app.checked(t, user, twoPeople)
		mapping := strings.TrimSuffix(contractColumns, "}") + `,"options":` + options + `}`
		bulkFrom(t, app.send(t, user, http.MethodPut, "/v1/batches/"+b.ID+"/mapping", mapping), http.StatusOK)
		bulkFrom(t, app.send(t, user, http.MethodPost, "/v1/batches/"+b.ID+"/start", ""), http.StatusOK)
		app.runJobs(t)
		rows, _ := app.bulkRows(t, user, b.ID, "")
		got := app.send(t, user, http.MethodGet, "/v1/documents/"+rows[0].DocumentID, "")
		var document struct {
			ExpiresAt    *time.Time `json:"expires_at"`
			ReminderDays []int      `json:"reminder_days"`
		}
		if err := json.Unmarshal(got.Data, &document); err != nil || got.status != http.StatusOK || document.ExpiresAt == nil {
			t.Fatalf("document: %d %s", got.status, got.body)
		}
		return time.Until(*document.ExpiresAt).Hours() / 24, document.ReminderDays
	}

	if days, reminders := terms(`{}`); days < 9 || days > 10 || !slices.Equal(reminders, []int{2}) {
		t.Errorf("of the organization: %v days, reminders %v", days, reminders)
	}
	own := time.Now().AddDate(0, 0, 20).UTC().Format(time.RFC3339)
	if days, reminders := terms(`{"expires_at":"` + own + `","reminder_days":[]}`); days < 19 || days > 20 || len(reminders) != 0 {
		t.Errorf("of the batch: %v days, reminders %v", days, reminders)
	}

	b := app.checked(t, user, twoPeople)
	wrong := strings.TrimSuffix(contractColumns, "}") + `,"options":{"reminder_days":[400]}}`
	app.assert(t, user, http.MethodPut, "/v1/batches/"+b.ID+"/mapping", wrong, http.StatusUnprocessableEntity, "fields_invalid")
}

// Whoever has started a batch can lose the right to send before its rows are sent.
func TestBatch_SenderRevoked(t *testing.T) {
	const member = `organization_member WHERE organization_id = $1 AND user_id = '`
	for name, c := range map[string]struct {
		byKey  bool
		revoke string
	}{
		"removed member": {false, `DELETE FROM ` + member + testutil.User2.ID + `'`},
		"made a viewer":  {false, `UPDATE organization_member SET role = 'viewer' WHERE organization_id = $1 AND user_id = '` + testutil.User2.ID + `'`},
		"disabled key":   {true, `UPDATE api_key SET enabled = false WHERE organization_id = $1`},
		"expired key":    {true, `UPDATE api_key SET expires_at = now() - interval '2 days' WHERE organization_id = $1`},
		"deleted key":    {true, `DELETE FROM api_key WHERE organization_id = $1`},
	} {
		t.Run(name, func(t *testing.T) {
			app := newAccessApp(t)
			app.useMail(t)
			org := app.organization(t, models.OrganizationRoleMember)
			owner, sender := as(t, testutil.User1, org), as(t, testutil.User2, org)
			if c.byKey {
				sender = app.asKey(t, org)
			}
			b := app.checked(t, sender, twoPeople)
			bulkFrom(t, app.send(t, sender, http.MethodPost, "/v1/batches/"+b.ID+"/start", ""), http.StatusOK)
			app.exec(t, c.revoke, org)
			app.runJobs(t)

			if b = app.bulk(t, owner, b.ID); b.Counts.Failed != 2 || app.count(t, "document", org) != 0 {
				t.Errorf("%+v, %d documents", b, app.count(t, "document", org))
			}
		})
	}
}
