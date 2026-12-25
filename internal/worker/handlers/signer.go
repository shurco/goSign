package handlers

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/shurco/gosign/internal/config"
	"github.com/shurco/gosign/internal/jobs"
	"github.com/shurco/gosign/internal/mail"
	"github.com/shurco/gosign/internal/models"
	"github.com/shurco/gosign/internal/queries"
	"github.com/shurco/gosign/internal/sms"
	"github.com/shurco/gosign/pkg/logging"
)

// readSigner gives nil if the signer has been removed.
func readSigner(ctx context.Context, repo *queries.SubmissionRepository, orgID, signerID string) (*queries.SignerMessage, error) {
	signer, err := repo.GetSignerMessage(ctx, orgID, signerID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	return signer, err
}

func signingLink(signer *queries.SignerMessage) string {
	return config.Data().AppLink("/s/" + signer.Slug)
}

// signerMail asks for a signature only while the signer can give it. The finished document goes to
// everybody who has signed, also after the organization is archived.
func signerMail(ctx context.Context, job jobs.Job, p jobs.Mail) error {
	repo := queries.NewSubmissionRepository(queries.DB.Pool)
	signer, err := readSigner(ctx, repo, p.OrgID, p.SignerID)
	if err != nil || signer == nil || strings.TrimSpace(signer.Email) == "" || p.Template != "completed" && !signer.Open {
		return err
	}
	err = mail.Send(ctx, p.Template, signer.Locale, signer.Email, mail.Vars{ID: job.ID, OrgID: p.OrgID, Data: map[string]any{
		"RecipientName": signer.Name,
		"DocumentName":  signer.DocumentName,
		"SigningLink":   signingLink(signer),
	}})
	if err != nil || p.Template != "invitation" {
		return err
	}

	// The journal says that the email was sent, so the event waits until the mail server has it. A
	// failure must not repeat the email.
	err = repo.CreateEvent(context.WithoutCancel(ctx), p.OrgID, &models.Event{
		ID: uuid.NewString(), Type: models.EventSubmitterSent, ResourceType: "submitter", ResourceID: p.SignerID, CreatedAt: time.Now(),
	})
	if err != nil {
		logging.Log.Error().Err(err).Str("submitter_id", p.SignerID).Msg("The email was sent, but its event is not stored")
	}
	return nil
}

func signerSMS(ctx context.Context, _ jobs.Job, p jobs.SMS) error {
	signer, err := readSigner(ctx, queries.NewSubmissionRepository(queries.DB.Pool), p.OrgID, p.SignerID)
	if err != nil || signer == nil || strings.TrimSpace(signer.Phone) == "" {
		return err
	}
	return sms.Send(ctx, signer.Phone, "Your document is completed. Download: "+signingLink(signer))
}
