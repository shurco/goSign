package handlers

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/shurco/gosign/internal/models"
	"github.com/shurco/gosign/internal/queries"
	"github.com/shurco/gosign/internal/services"
	"github.com/shurco/gosign/internal/testutil"
	"github.com/shurco/gosign/pkg/notification"
)

// poolProbe records how many pool connections are in use while a message is sent.
type poolProbe struct {
	kind models.NotificationType
	pool *pgxpool.Pool
	held []int32
}

func (p *poolProbe) Type() models.NotificationType { return p.kind }

func (p *poolProbe) Send(context.Context, *models.Notification) error {
	p.held = append(p.held, p.pool.Stat().AcquiredConns())
	return nil
}

// Mail and SMS gateways can be slow, and the pool is small.
func TestFinalizeIfCompleted_SendsWithoutAConnection(t *testing.T) {
	pool := testutil.NewTestDB(t)
	submissionID := uuid.NewString()

	if _, err := pool.Exec(t.Context(), `
		INSERT INTO submission (id, template_id, created_by_user_id, slug, source, submitters_order, organization_id)
		SELECT $1, id, $2, $3, 'link', 'preserved', organization_id FROM template LIMIT 1
	`, submissionID, testutil.User1.ID, uuid.NewString()); err != nil {
		t.Fatalf("insert submission: %v", err)
	}
	for _, email := range []string{"a@example.com", "b@example.com"} {
		if _, err := pool.Exec(t.Context(), `
			INSERT INTO submitter (id, submission_id, email, phone, slug, status)
			VALUES ($1, $2, $3, '+10000000000', $4, 'completed')
		`, uuid.NewString(), submissionID, email, uuid.NewString()); err != nil {
			t.Fatalf("insert submitter: %v", err)
		}
	}

	mail := &poolProbe{kind: models.NotificationTypeEmail, pool: pool}
	sms := &poolProbe{kind: models.NotificationTypeSMS, pool: pool}
	svc := notification.NewService()
	svc.RegisterProvider(mail)
	svc.RegisterProvider(sms)

	h := &PublicSigningHandler{
		pool:            pool,
		notificationSvc: svc,
		completedDoc: &services.CompletedDocumentBuilder{
			Pool:            pool,
			TemplateQueries: &queries.TemplateQueries{Pool: pool},
			PagesDir:        t.TempDir(),
			SignedDir:       t.TempDir(),
		},
	}
	h.finalizeIfCompleted(t.Context(), submissionID, "https://sign.example.com")

	for name, probe := range map[string]*poolProbe{"email": mail, "sms": sms} {
		if len(probe.held) != 2 {
			t.Fatalf("%s: sent %d messages, want 2", name, len(probe.held))
		}
		for _, held := range probe.held {
			if held != 0 {
				t.Errorf("%s: %d pool connections held while sending, want 0", name, held)
			}
		}
	}
}
