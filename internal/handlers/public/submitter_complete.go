package handlers

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/gofiber/fiber/v3"
	"github.com/jackc/pgx/v5"
	"github.com/rs/zerolog/log"

	"github.com/shurco/gosign/internal/jobs"
	"github.com/shurco/gosign/internal/mail"
	"github.com/shurco/gosign/internal/models"
	"github.com/shurco/gosign/internal/queries"
	"github.com/shurco/gosign/internal/sms"
	"github.com/shurco/gosign/pkg/logging"
	"github.com/shurco/gosign/pkg/utils/webutil"
)

// afterCompletion is the time for the webhooks and the PDF of a finished document.
const afterCompletion = 30 * time.Second

type completeRequest struct {
	Fields map[string]any `json:"fields" validate:"required"`
}

// Complete stores field values and marks submitter completed.
// @Summary Complete signing
// @Description Stores the submitter fields and marks the submitter as completed. The last signature finishes the document: every signer with an address or a phone number gets a message with the link, in the background.
// @Tags public-signing
// @Accept json
// @Produce json
// @Param slug path string true "Submitter slug"
// @Param body body completeRequest true "Fields payload"
// @Success 200 {object} map[string]any
// @Failure 400 {object} map[string]any
// @Failure 409 {object} map[string]any
// @Router /v1/public/sign/{slug}/complete [post]
func (h *PublicSigningHandler) Complete(c fiber.Ctx) error {
	slug := c.Params("slug")
	if slug == "" {
		return webutil.Response(c, fiber.StatusNotFound, "Not found", nil)
	}

	var req completeRequest
	if err := parseAndValidate(c, &req); err != nil {
		return err
	}

	metadata := map[string]any{"fields": req.Fields}
	if location := h.location(c.IP()); location != nil {
		metadata["location"] = location
	}
	metadataJSON, err := json.Marshal(metadata)
	if err != nil {
		return webutil.Response(c, fiber.StatusBadRequest, "Invalid fields payload", nil)
	}

	finished, err := h.complete(c.Context(), slug, string(metadataJSON), c.IP())
	if errors.Is(err, pgx.ErrNoRows) {
		return h.refusal(c, slug, "Submitter not found")
	}
	if err != nil {
		log.Error().Err(err).Msg("Failed to complete signing")
		return webutil.Response(c, fiber.StatusInternalServerError, "Failed to complete signing", nil)
	}
	if finished != nil {
		go h.afterCompletion(*finished)
	}

	return webutil.Response(c, fiber.StatusOK, "completed", map[string]any{"slug": slug})
}

// location is where the signer is, for the certificate. It is nil if nobody knows.
func (h *PublicSigningHandler) location(ip string) map[string]any {
	if h.geolocationSvc == nil || ip == "" {
		return nil
	}
	found := h.geolocationSvc.GetLocation(ip)
	if found == nil || found.Full == "" {
		return nil
	}
	return map[string]any{"city": found.City, "country": found.Country, "full": found.Full}
}

// finishedDocument is a document with the last signature.
type finishedDocument struct{ ID, OrgID string }

// complete stores the signature. The last one of the document also puts the messages to all signers
// into the queue, in the same transaction, and returns the document. It gives pgx.ErrNoRows if the
// signer cannot sign.
func (h *PublicSigningHandler) complete(ctx context.Context, slug, metadata, ip string) (*finishedDocument, error) {
	// Read before the transaction: with its connection in hand, a wait for another one could be a
	// deadlock. Without a mail server the emails would only fail for a day.
	sendEmail, sendSMS := canSend(mail.Ready(ctx)), canSend(sms.Ready(ctx))

	var (
		finished *finishedDocument
		skipped  int
	)
	err := pgx.BeginFunc(ctx, h.pool, func(tx pgx.Tx) error {
		// Two last signers at the same moment wait here for each other, else each of them sees a
		// document that is not finished.
		var submissionID string
		err := tx.QueryRow(ctx, `
			SELECT d.id FROM submission d JOIN submitter s ON s.submission_id = d.id WHERE s.slug = $1 FOR NO KEY UPDATE OF d
		`, slug).Scan(&submissionID)
		if err != nil {
			return err
		}
		if err := storeSignature(ctx, tx, slug, metadata, ip); err != nil {
			return err
		}
		if finished, err = markFinished(ctx, tx, submissionID); err != nil || finished == nil {
			return err
		}
		skipped, err = enqueueCompleted(ctx, tx, *finished, sendEmail, sendSMS)
		return err
	})
	if err == nil && skipped > 0 {
		logging.Log.Warn().Str("submission_id", finished.ID).Int("signers", skipped).
			Msg("The document is finished, but signers get no message: email or SMS is not configured")
	}
	return finished, err
}

// canSend tells whether to queue a message. It is also true if the settings could not be read: the
// worker reads them again, and nothing else would queue the message later.
func canSend(ready bool, err error) bool {
	if err != nil {
		log.Warn().Err(err).Msg("The settings cannot be read, the messages are queued anyway")
		return true
	}
	return ready
}

func storeSignature(ctx context.Context, tx pgx.Tx, slug, metadata, ip string) error {
	var submitterID string
	return tx.QueryRow(ctx, `
		WITH upd AS (
			UPDATE submitter s
			SET metadata = COALESCE(s.metadata, '{}'::jsonb) || $2::jsonb,
			    status = 'completed',
			    completed_at = NOW(),
			    updated_at = NOW(),
			    ip = $3::inet
			WHERE s.slug = $1 AND `+queries.UnfinishedSignerSQL+`
			RETURNING s.id, s.submission_id
		)
		INSERT INTO event (id, type, resource_type, resource_id, metadata_json, ip, created_at)
		SELECT gen_random_uuid(), 'submitter.completed', 'submission', submission_id,
		       jsonb_build_object('submitter_id', id), $3::inet, NOW()
		FROM upd
		RETURNING metadata_json->>'submitter_id'
	`, slug, metadata, ip).Scan(&submitterID)
}

// markFinished returns nil if somebody still has to sign, or if the document was finished before.
func markFinished(ctx context.Context, tx pgx.Tx, submissionID string) (*finishedDocument, error) {
	finished := finishedDocument{ID: submissionID}
	err := tx.QueryRow(ctx, `
		UPDATE submission
		SET preferences = COALESCE(preferences, '{}'::jsonb) || jsonb_build_object('completed_at', NOW(), 'completed_notified_at', NOW()),
		    updated_at = NOW()
		WHERE id = $1
		  AND NOT (COALESCE(preferences, '{}'::jsonb) ? 'completed_notified_at')
		  AND NOT EXISTS (SELECT 1 FROM submitter WHERE submission_id = $1 AND COALESCE(status, 'pending') <> 'completed')
		RETURNING organization_id
	`, submissionID).Scan(&finished.OrgID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	return &finished, err
}

// enqueueCompleted tells the signers that the document is finished. It counts those who have given an
// address or a phone number and get nothing.
func enqueueCompleted(ctx context.Context, tx pgx.Tx, document finishedDocument, sendEmail, sendSMS bool) (skipped int, err error) {
	rows, err := tx.Query(ctx, `SELECT id, COALESCE(email, ''), COALESCE(phone, '') FROM submitter WHERE submission_id = $1`, document.ID)
	if err != nil {
		return 0, err
	}
	signers, err := pgx.CollectRows(rows, pgx.RowToStructByPos[struct{ ID, Email, Phone string }])
	if err != nil {
		return 0, fmt.Errorf("read the signers: %w", err)
	}
	for _, signer := range signers {
		hasEmail, hasPhone := strings.TrimSpace(signer.Email) != "", strings.TrimSpace(signer.Phone) != ""
		if hasEmail && sendEmail {
			err := jobs.Enqueue(ctx, tx, jobs.KindMail, jobs.Mail{OrgID: document.OrgID, Template: "completed", SignerID: signer.ID}, time.Time{})
			if err != nil {
				return 0, err
			}
		}
		if hasPhone && sendSMS {
			if err := jobs.Enqueue(ctx, tx, jobs.KindSMS, jobs.SMS{OrgID: document.OrgID, SignerID: signer.ID}, time.Time{}); err != nil {
				return 0, err
			}
		}
		if (hasEmail || hasPhone) && !(hasEmail && sendEmail) && !(hasPhone && sendSMS) {
			skipped++
		}
	}
	return skipped, nil
}

// afterCompletion does what can fail without harm: the webhooks, and the PDF, which is built again
// when somebody asks for it.
func (h *PublicSigningHandler) afterCompletion(document finishedDocument) {
	ctx, cancel := context.WithTimeout(context.Background(), afterCompletion)
	defer cancel()

	if h.webhooks != nil {
		h.webhooks.SendEvent(ctx, document.OrgID, &models.WebhookEvent{
			Type:      models.EventSubmissionCompleted,
			Timestamp: time.Now(),
			Data:      map[string]any{"submission_id": document.ID},
		})
	}
	if h.completedDoc == nil {
		return
	}
	if _, err := h.completedDoc.EnsureCompletedPDF(ctx, document.ID); err != nil {
		log.Warn().Err(err).Str("submission_id", document.ID).Msg("Failed to build the completed document")
	}
}
