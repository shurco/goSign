package handlers_test

import (
	"context"
	"crypto/sha256"
	"testing"
	"time"

	"github.com/shurco/firmisto/internal/authz"
	"github.com/shurco/firmisto/internal/queries"
	"github.com/shurco/firmisto/internal/signing"
	"github.com/shurco/firmisto/internal/testutil"
	"github.com/shurco/firmisto/internal/testutil/mailbox"
)

// The worker runs the jobs of internal/signing with its own service and the real time.
func TestDocuments(t *testing.T) {
	pool, previous := testutil.NewTestDB(t), queries.DB
	queries.New(pool)
	t.Cleanup(func() { queries.DB = previous })
	box := mailbox.Use(t, pool, nil)

	author := authz.Principal{Kind: authz.KindUser, UserID: testutil.User1.ID, OrgID: testutil.User1.OrganizationID, Role: authz.RoleOwner}
	var template string
	err := pool.QueryRow(t.Context(), `
		INSERT INTO template (slug, name, source, organization_id, content)
		VALUES ('contract', 'Contract', 'web', $1, '{"version":1,"roles":[{"id":"ann","name":"Ann"}],
			"pages":[{"id":"page","file_id":"page","name":"First page"}],
			"fields":[{"id":"name","type":"text","name":"Name","role_id":"ann","places":[{"page_id":"page","w":0.1,"h":0.1}]}]}')
		RETURNING id::text
	`, author.OrgID).Scan(&template)
	if err != nil {
		t.Fatal(err)
	}
	service := signing.New(pool, signing.Options{
		AppURL: mailbox.AppURL,
		Now:    func() time.Time { return time.Now().Add(-2 * time.Hour) }, // so that a deadline has passed by now
		Pages: func(context.Context, string, []string) (map[string]queries.File, error) {
			hash := sha256.Sum256(nil)
			return map[string]queries.File{"page": {SHA256: hash[:], Width: 612, Height: 792}}, nil
		},
	})
	send := func(deadline *time.Time) *signing.Document {
		t.Helper()
		doc, err := service.Create(t.Context(), author, signing.CreateInput{
			TemplateID: template, ExpiresAt: deadline, Send: true,
			Signers: []signing.SignerInput{{RoleID: "ann", Name: "Ann", Email: "ann@example.com", Delivery: "email"}},
		}, signing.Meta{})
		if err != nil {
			t.Fatal(err)
		}
		return doc
	}

	send(nil)
	token := box.One(t, "ann@example.com").Link(t, "/s/")
	if view, err := service.View(t.Context(), token); err != nil || view.Status != signing.DocumentSent {
		t.Errorf("view = %+v, %v, want the document", view, err)
	}

	deadline := time.Now().Add(-time.Hour)
	expired := send(&deadline)
	if mails := box.Run(t); len(mails) != 0 { // the job for the deadline adds the email to the author
		t.Errorf("emails = %+v, want no invitation", mails)
	}
	box.One(t, testutil.User1.Email)
	if report, err := service.VerifyChain(t.Context(), author.OrgID, expired.ID); err != nil || !report.OK {
		t.Errorf("chain = %+v, %v, want no break", report, err)
	}
	var status string
	if err := pool.QueryRow(t.Context(), `SELECT status FROM document WHERE id = $1`, expired.ID).Scan(&status); err != nil || status != signing.DocumentExpired {
		t.Errorf("status = %q, %v, want expired", status, err)
	}
}
