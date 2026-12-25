package handlers

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/gofiber/fiber/v3"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/rs/zerolog/log"

	"github.com/shurco/gosign/internal/config"
	"github.com/shurco/gosign/internal/models"
	"github.com/shurco/gosign/internal/queries"
	"github.com/shurco/gosign/internal/services"
	"github.com/shurco/gosign/pkg/geolocation"
	"github.com/shurco/gosign/pkg/notification"
	"github.com/shurco/gosign/pkg/utils/webutil"
)

// WebhookSender delivers an event to all subscribed webhooks of the organization.
// Implemented by *services.WebhookNotifier.
type WebhookSender interface {
	SendEvent(ctx context.Context, orgID string, event *models.WebhookEvent)
}

// GeoLocator resolves an IP address to a human-readable location.
// Implemented by the worker gRPC adapter (internal/rpc/workerclient).
type GeoLocator interface {
	GetLocation(ip string) *geolocation.Location
}

// PublicSigningHandler exposes public (no-auth) endpoints for signing by slug.
// This is used by the signer-facing UI at /s/:slug.
type PublicSigningHandler struct {
	pool            *pgxpool.Pool
	templateQueries *queries.TemplateQueries
	notificationSvc *notification.Service
	completedDoc    *services.CompletedDocumentBuilder
	geolocationSvc  GeoLocator
	webhooks        WebhookSender
}

func NewPublicSigningHandler(
	pool *pgxpool.Pool,
	templateQueries *queries.TemplateQueries,
	notificationSvc *notification.Service,
	completedDoc *services.CompletedDocumentBuilder,
	geolocationSvc GeoLocator,
	webhooks WebhookSender,
) *PublicSigningHandler {
	return &PublicSigningHandler{
		pool:            pool,
		templateQueries: templateQueries,
		notificationSvc: notificationSvc,
		completedDoc:    completedDoc,
		geolocationSvc:  geolocationSvc,
		webhooks:        webhooks,
	}
}

type getBySlugResponse struct {
	Template         *models.Template  `json:"template"`
	Submitter        *models.Submitter `json:"submitter"`
	SubmissionStatus string            `json:"submission_status"`
}

// finishedResponse is what the page shows of a finished or declined signing. The slug is in the QR
// code of the document, so any reader of a paper copy can ask for it.
type finishedResponse struct {
	Template             finishedTemplate `json:"template"`
	Submitter            finishedSigner   `json:"submitter"`
	SubmissionStatus     string           `json:"submission_status"`
	CompletedDocumentURL string           `json:"completed_document_url,omitempty"`
}

type finishedTemplate struct {
	Name string `json:"name"`
}

type finishedSigner struct {
	Name        string                 `json:"name"`
	Status      models.SubmitterStatus `json:"status"`
	CompletedAt *time.Time             `json:"completed_at,omitempty"`
	DeclinedAt  *time.Time             `json:"declined_at,omitempty"`
}

// GetBySlug returns template + submitter data for the signing portal.
// @Summary Get signing data by slug
// @Description Returns submitter and resolved template data for public signing UI. Once the signer or the document is finished or declined: only the names, the status, the dates and the address of the finished document.
// @Tags public-signing
// @Produce json
// @Param slug path string true "Submitter slug"
// @Success 200 {object} map[string]any
// @Failure 404 {object} map[string]any
// @Router /v1/public/sign/{slug} [get]
func (h *PublicSigningHandler) GetBySlug(c fiber.Ctx) error {
	slug := c.Params("slug")
	if slug == "" {
		return webutil.Response(c, fiber.StatusNotFound, "Not found", nil)
	}

	ctx := c.Context()

	// Fetch submitter + the organization of the document (via submission).
	var (
		submitterID    string
		submissionID   string
		name           string
		email          string
		phone          string
		status         string
		completedAt    *time.Time
		declinedAt     *time.Time
		openedAt       *time.Time
		updatedAt      time.Time
		organizationID string
		metaJSONString string
	)

	err := h.pool.QueryRow(ctx, `
		SELECT
			s.id,
			s.submission_id,
			COALESCE(s.name, ''),
			COALESCE(s.email, ''),
			COALESCE(s.phone, ''),
			COALESCE(s.status, 'pending') AS status,
			s.completed_at,
			s.declined_at,
			s.opened_at,
			s.updated_at,
			sub.organization_id,
			COALESCE(s.metadata, '{}'::jsonb)::text AS metadata_json
		FROM submitter s
		JOIN submission sub ON sub.id = s.submission_id
		WHERE s.slug = $1
		LIMIT 1
	`, slug).Scan(
		&submitterID,
		&submissionID,
		&name,
		&email,
		&phone,
		&status,
		&completedAt,
		&declinedAt,
		&openedAt,
		&updatedAt,
		&organizationID,
		&metaJSONString,
	)
	if err != nil {
		return webutil.Response(c, fiber.StatusNotFound, "Submission not found", nil)
	}

	tpl, err := h.templateQueries.TemplateForSubmission(ctx, organizationID, submissionID)
	if err != nil || tpl == nil {
		return webutil.Response(c, fiber.StatusNotFound, "Template not found", nil)
	}

	// Compute overall submission status (based on all submitters).
	submissionStatus := "pending"
	_ = h.pool.QueryRow(ctx, `
		SELECT CASE
			WHEN bool_and(COALESCE(s.status, 'pending') = 'completed') THEN 'completed'
			WHEN bool_or(COALESCE(s.status, 'pending') = 'declined') THEN 'declined'
			WHEN bool_or(COALESCE(s.status, 'pending') = 'opened')
				OR sum(CASE WHEN COALESCE(s.status, 'pending') = 'completed' THEN 1 ELSE 0 END) > 0
				THEN 'in_progress'
			ELSE 'pending'
		END AS status
		FROM submitter s
		WHERE s.submission_id = $1
		GROUP BY s.submission_id
		LIMIT 1
	`, submissionID).Scan(&submissionStatus)

	// Build submitter model. For public UI we only need a subset, but keep it consistent.
	submitter := &models.Submitter{
		ID:           submitterID,
		Name:         name,
		Email:        email,
		Phone:        phone,
		Slug:         slug,
		Status:       models.SubmitterStatus(status),
		SubmissionID: submissionID,
		CompletedAt:  completedAt,
		DeclinedAt:   declinedAt,
		OpenedAt:     openedAt,
	}

	// Backfill timestamps for legacy rows where status was set without *_at.
	// This prevents the signer UI from showing empty "Completed on:" / "Declined on:".
	switch submitter.Status {
	case models.SubmitterStatusCompleted:
		if submitter.CompletedAt == nil {
			submitter.CompletedAt = &updatedAt
		}
	case models.SubmitterStatusDeclined:
		if submitter.DeclinedAt == nil {
			submitter.DeclinedAt = &updatedAt
		}
	case models.SubmitterStatusOpened:
		if submitter.OpenedAt == nil {
			submitter.OpenedAt = &updatedAt
		}
	}

	// A completed document has only signers who have completed.
	if submitter.Status == models.SubmitterStatusCompleted || submissionStatus == "declined" {
		resp := finishedResponse{
			Template:         finishedTemplate{Name: tpl.Name},
			Submitter:        finishedSigner{submitter.Name, submitter.Status, submitter.CompletedAt, submitter.DeclinedAt},
			SubmissionStatus: submissionStatus,
		}
		if submissionStatus == "completed" {
			resp.CompletedDocumentURL = fmt.Sprintf("/public/sign/%s/document", slug)
		}
		return webutil.Response(c, fiber.StatusOK, "ok", resp)
	}

	// Resolve template fields for this particular submitter.
	// - Multi-signer templates have fields assigned to template submitter IDs.
	// - We store the mapping in submitter.metadata.template_submitter_id when creating the signing.
	// - For legacy/single-signer flows (no mapping), we fallback to "assign all fields to this signer".
	var meta map[string]any
	_ = json.Unmarshal([]byte(metaJSONString), &meta)
	templateSubmitterID, _ := meta["template_submitter_id"].(string)

	if templateSubmitterID != "" {
		for i := range tpl.Fields {
			if tpl.Fields[i].SubmitterID == templateSubmitterID {
				tpl.Fields[i].SubmitterID = submitter.ID
			}
		}
	} else {
		for i := range tpl.Fields {
			tpl.Fields[i].SubmitterID = submitter.ID
		}
	}

	tpl.OrganizationID = "" // not for signers
	resp := getBySlugResponse{
		Template:         tpl,
		Submitter:        submitter,
		SubmissionStatus: submissionStatus,
	}

	return webutil.Response(c, fiber.StatusOK, "ok", resp)
}

// unfinishedSQL is true while the signer s may sign or decline: the signer has done neither, nobody
// else has declined, and the document is not archived, which means expired or cancelled. It belongs
// into the UPDATE itself, so that of a complete and a decline at the same moment only one wins.
const unfinishedSQL = `s.status NOT IN ('completed', 'declined')
	AND EXISTS (SELECT 1 FROM submission d WHERE d.id = s.submission_id AND d.archived_at IS NULL)
	AND NOT EXISTS (SELECT 1 FROM submitter o WHERE o.submission_id = s.submission_id AND o.status = 'declined')`

// refusal answers a request whose UPDATE found no signer: 409 if the signing is finished, else 404.
func (h *PublicSigningHandler) refusal(c fiber.Ctx, slug, notFound string) error {
	var unfinished bool
	err := h.pool.QueryRow(c.Context(), `SELECT `+unfinishedSQL+` FROM submitter s WHERE s.slug = $1`, slug).Scan(&unfinished)
	if err == nil && !unfinished {
		return webutil.Response(c, fiber.StatusConflict, "The document is already completed, declined or expired", nil)
	}
	return webutil.Response(c, fiber.StatusNotFound, notFound, nil)
}

type completeRequest struct {
	Fields map[string]any `json:"fields" validate:"required"`
}

// Open marks the submitter as opened (best-effort). A finished signing stays as it is.
// @Summary Mark submitter opened
// @Description Marks the submitter as opened (best-effort) and records a dashboard activity event. Changes nothing once the signing is completed, declined or expired.
// @Tags public-signing
// @Param slug path string true "Submitter slug"
// @Success 200 {object} map[string]any
// @Router /v1/public/sign/{slug}/open [post]
func (h *PublicSigningHandler) Open(c fiber.Ctx) error {
	slug := c.Params("slug")
	if slug == "" {
		return webutil.Response(c, fiber.StatusNotFound, "Not found", nil)
	}

	// Also record an event for the submission dashboard (best-effort).
	clientIP := webutil.ClientIP(c)
	_, _ = h.pool.Exec(c.Context(), `
		WITH upd AS (
			UPDATE submitter s
			SET opened_at = COALESCE(s.opened_at, NOW()),
			    status = 'opened',
			    updated_at = NOW(),
			    ip = COALESCE(s.ip, $2::inet)
			WHERE s.slug = $1 AND `+unfinishedSQL+`
			RETURNING s.id, s.submission_id
		)
		INSERT INTO event (id, type, resource_type, resource_id, metadata_json, ip, created_at)
		SELECT gen_random_uuid(), 'submitter.opened', 'submission', submission_id,
		       jsonb_build_object('submitter_id', id), $2::inet, NOW()
		FROM upd
	`, slug, clientIP)

	return webutil.Response(c, fiber.StatusOK, "opened", map[string]any{"slug": slug})
}

type updateSubmitterRequest struct {
	Email string `json:"email" validate:"required,email"`
	Name  string `json:"name" validate:"required"`
}

// UpdateSubmitter updates submitter with email and name, and sends confirmation.
// @Summary Update submitter info
// @Description Updates submitter email and name, and sends a confirmation email (best-effort).
// @Tags public-signing
// @Accept json
// @Produce json
// @Param slug path string true "Submitter slug"
// @Param body body updateSubmitterRequest true "Update payload"
// @Success 200 {object} map[string]any
// @Failure 400 {object} map[string]any
// @Failure 409 {object} map[string]any
// @Router /v1/public/sign/{slug}/update [post]
func (h *PublicSigningHandler) UpdateSubmitter(c fiber.Ctx) error {
	slug := c.Params("slug")
	if slug == "" {
		return webutil.Response(c, fiber.StatusNotFound, "Not found", nil)
	}

	var req updateSubmitterRequest
	if err := parseAndValidate(c, &req); err != nil {
		return err
	}

	// Validate email format on backend as well
	if req.Email == "" || req.Name == "" {
		return webutil.Response(c, fiber.StatusBadRequest, "Email and name are required", nil)
	}

	ctx := c.Context()
	tag, err := h.pool.Exec(ctx, `
		UPDATE submitter s
		SET name = $2,
		    email = $3,
		    updated_at = NOW()
		WHERE s.slug = $1
		  AND (COALESCE(s.name, '') = '' OR COALESCE(s.email, '') = '')
		  AND `+unfinishedSQL, slug, req.Name, req.Email)
	if err != nil {
		log.Warn().Err(err).Str("slug", slug).Msg("Failed to update submitter")
		return webutil.Response(c, fiber.StatusInternalServerError, "Failed to update submitter", nil)
	}
	if tag.RowsAffected() == 0 {
		return h.refusal(c, slug, "Submitter not found or already has email/name")
	}

	// Send confirmation email (best-effort)
	if h.notificationSvc != nil && h.notificationSvc.CanSend(models.NotificationTypeEmail) {
		signingURL := config.Data().AppLink("/s/" + slug)
		n := &models.Notification{
			ID:        uuid.NewString(),
			Type:      models.NotificationTypeEmail,
			Recipient: req.Email,
			Subject:   "Document signing invitation",
			Body:      fmt.Sprintf("Hello %s,\n\nYou have been invited to sign a document.\n\nSign here: %s\n", req.Name, signingURL),
			Context:   map[string]any{},
		}
		if err := h.notificationSvc.Send(n); err != nil {
			log.Warn().Err(err).Str("email", req.Email).Msg("Failed to send confirmation email")
		}
	}

	return webutil.Response(c, fiber.StatusOK, "updated", map[string]any{"slug": slug})
}

// Complete stores field values and marks submitter completed.
// @Summary Complete signing
// @Description Stores the submitter fields, marks the submitter as completed, and triggers finalization of the completed document (best-effort).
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

	// Mark as completed and return ids (single statement).
	clientIP := webutil.ClientIP(c)

	// Determine location from IP address (saved once, used later for certificate)
	var locationData map[string]any
	if h.geolocationSvc != nil && clientIP != "" {
		loc := h.geolocationSvc.GetLocation(clientIP)
		if loc != nil && loc.Full != "" {
			locationData = map[string]any{
				"city":    loc.City,
				"country": loc.Country,
				"full":    loc.Full,
			}
			log.Debug().Str("ip", clientIP).Str("location", loc.Full).Msg("Location determined for IP")
		} else {
			log.Debug().Str("ip", clientIP).Msg("Location not found for IP")
		}
	} else {
		if h.geolocationSvc == nil {
			log.Debug().Msg("Geolocation service not initialized")
		}
		if clientIP == "" {
			log.Debug().Msg("Client IP is empty")
		}
	}

	// Build metadata with fields and location
	metadataUpdates := map[string]any{
		"fields": req.Fields,
	}
	if locationData != nil {
		metadataUpdates["location"] = locationData
	}
	metadataJSON, err := json.Marshal(metadataUpdates)
	if err != nil {
		return webutil.Response(c, fiber.StatusBadRequest, "Invalid fields payload", nil)
	}

	var submissionID string
	err = h.pool.QueryRow(c.Context(), `
		WITH upd AS (
			UPDATE submitter s
			SET metadata = COALESCE(s.metadata, '{}'::jsonb) || $2::jsonb,
			    status = 'completed',
			    completed_at = NOW(),
			    updated_at = NOW(),
			    ip = $3::inet
			WHERE s.slug = $1 AND `+unfinishedSQL+`
			RETURNING s.id, s.submission_id
		), ev AS (
			INSERT INTO event (id, type, resource_type, resource_id, metadata_json, ip, created_at)
			SELECT gen_random_uuid(), 'submitter.completed', 'submission', submission_id,
			       jsonb_build_object('submitter_id', id), $3::inet, NOW()
			FROM upd
		)
		SELECT submission_id
		FROM upd
		LIMIT 1
	`, slug, string(metadataJSON), clientIP).Scan(&submissionID)
	if errors.Is(err, pgx.ErrNoRows) {
		return h.refusal(c, slug, "Submitter not found")
	}
	if err != nil {
		log.Error().Err(err).Msg("Failed to complete signing")
		return webutil.Response(c, fiber.StatusInternalServerError, "Failed to complete signing", nil)
	}

	// Best-effort finalization (generate completed PDF + auto-send links).
	// Uses a DB idempotency flag in submission.preferences, so concurrent completions won't double-send.
	ctxAsync, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	go func() {
		defer cancel()
		h.finalizeIfCompleted(ctxAsync, submissionID)
	}()

	return webutil.Response(c, fiber.StatusOK, "completed", map[string]any{"slug": slug})
}

type declineRequest struct {
	Reason string `json:"reason,omitempty"`
}

// Decline marks submitter declined.
// @Summary Decline signing
// @Description Marks the submitter as declined (optionally recording a decline reason) and records a dashboard activity event.
// @Tags public-signing
// @Accept json
// @Produce json
// @Param slug path string true "Submitter slug"
// @Param body body declineRequest false "Decline payload"
// @Success 200 {object} map[string]any
// @Failure 404 {object} map[string]any
// @Failure 409 {object} map[string]any
// @Router /v1/public/sign/{slug}/decline [post]
func (h *PublicSigningHandler) Decline(c fiber.Ctx) error {
	slug := c.Params("slug")
	if slug == "" {
		return webutil.Response(c, fiber.StatusNotFound, "Not found", nil)
	}

	var req declineRequest
	_ = c.Bind().JSON(&req) // optional

	clientIP := webutil.ClientIP(c)
	tag, err := h.pool.Exec(c.Context(), `
		WITH upd AS (
			UPDATE submitter s
			SET metadata = COALESCE(s.metadata, '{}'::jsonb) || jsonb_build_object('decline_reason', NULLIF($2, '')),
			    status = 'declined',
			    declined_at = NOW(),
			    updated_at = NOW()
			WHERE s.slug = $1 AND `+unfinishedSQL+`
			RETURNING s.id, s.submission_id
		)
		INSERT INTO event (id, type, resource_type, resource_id, metadata_json, ip, created_at)
		SELECT gen_random_uuid(), 'submitter.declined', 'submission', submission_id,
		       jsonb_build_object('submitter_id', id, 'reason', NULLIF($2, '')), $3::inet, NOW()
		FROM upd
	`, slug, req.Reason, clientIP)
	if err != nil {
		return webutil.Response(c, fiber.StatusInternalServerError, fmt.Sprintf("Failed to decline: %v", err), nil)
	}
	if tag.RowsAffected() == 0 {
		return h.refusal(c, slug, "Submitter not found")
	}

	return webutil.Response(c, fiber.StatusOK, "declined", map[string]any{"slug": slug})
}

// GetCompletedDocument returns the final PDF only when the whole submission is completed.
// Public access is protected by submitter slug entropy.
func (h *PublicSigningHandler) GetCompletedDocument(c fiber.Ctx) error {
	slug := c.Params("slug")
	if slug == "" {
		return webutil.Response(c, fiber.StatusNotFound, "Not found", nil)
	}
	if h.completedDoc == nil {
		return webutil.Response(c, fiber.StatusInternalServerError, "Document builder not configured", nil)
	}

	var submissionID string
	err := h.pool.QueryRow(c.Context(), `
		SELECT submission_id
		FROM submitter
		WHERE slug = $1
		LIMIT 1
	`, slug).Scan(&submissionID)
	if err != nil || submissionID == "" {
		return webutil.Response(c, fiber.StatusNotFound, "Submitter not found", nil)
	}

	ok, err := h.completedDoc.IsSubmissionFullyCompleted(c.Context(), submissionID)
	if err != nil {
		return webutil.Response(c, fiber.StatusInternalServerError, "Failed to check completion", nil)
	}
	if !ok {
		return webutil.Response(c, fiber.StatusConflict, "Submission not completed yet", nil)
	}

	path, err := h.completedDoc.EnsureCompletedPDF(c.Context(), submissionID)
	if err != nil {
		return webutil.Response(c, fiber.StatusInternalServerError, "Failed to build completed document", map[string]any{"error": err.Error()})
	}

	return c.Download(path, fmt.Sprintf("submission_%s.pdf", submissionID))
}

// GetCertificate returns the certificate PDF only when the whole submission is completed.
// Public access is protected by submitter slug entropy.
func (h *PublicSigningHandler) GetCertificate(c fiber.Ctx) error {
	slug := c.Params("slug")
	if slug == "" {
		return webutil.Response(c, fiber.StatusNotFound, "Not found", nil)
	}
	if h.completedDoc == nil {
		return webutil.Response(c, fiber.StatusInternalServerError, "Document builder not configured", nil)
	}

	var submissionID string
	err := h.pool.QueryRow(c.Context(), `
		SELECT submission_id
		FROM submitter
		WHERE slug = $1
		LIMIT 1
	`, slug).Scan(&submissionID)
	if err != nil || submissionID == "" {
		return webutil.Response(c, fiber.StatusNotFound, "Submitter not found", nil)
	}

	ok, err := h.completedDoc.IsSubmissionFullyCompleted(c.Context(), submissionID)
	if err != nil {
		return webutil.Response(c, fiber.StatusInternalServerError, "Failed to check completion", nil)
	}
	if !ok {
		return webutil.Response(c, fiber.StatusConflict, "Submission not completed yet", nil)
	}

	path, err := h.completedDoc.EnsureCertificatePDF(c.Context(), submissionID)
	if err != nil {
		return webutil.Response(c, fiber.StatusInternalServerError, "Failed to build certificate", map[string]any{"error": err.Error()})
	}

	return c.Download(path, fmt.Sprintf("submission_%s_certificate.pdf", submissionID))
}

func (h *PublicSigningHandler) RegisterRoutes(router fiber.Router) {
	router.Get("/sign/:slug", h.GetBySlug)
	router.Post("/sign/:slug/open", h.Open)
	router.Post("/sign/:slug/update", h.UpdateSubmitter)
	router.Post("/sign/:slug/complete", h.Complete)
	router.Get("/sign/:slug/document", h.GetCompletedDocument)
	router.Get("/sign/:slug/certificate", h.GetCertificate)
	router.Post("/sign/:slug/decline", h.Decline)
}

func (h *PublicSigningHandler) finalizeIfCompleted(ctx context.Context, submissionID string) {
	if h.pool == nil || h.completedDoc == nil {
		return
	}

	// Atomically mark "completed_notified_at" only once, and only when all submitters completed.
	var marked string
	err := h.pool.QueryRow(ctx, `
		WITH all_done AS (
			SELECT bool_and(COALESCE(status, 'pending') = 'completed') AS ok
			FROM submitter
			WHERE submission_id = $1
		), upd AS (
			UPDATE submission
			SET preferences = jsonb_set(
				jsonb_set(COALESCE(preferences, '{}'::jsonb), '{completed_at}', to_jsonb(NOW()), true),
				'{completed_notified_at}', to_jsonb(NOW()), true
			),
			    updated_at = NOW()
			WHERE id = $1
			  AND NOT (COALESCE(preferences, '{}'::jsonb) ? 'completed_notified_at')
			  AND (SELECT ok FROM all_done)
			RETURNING id::text
		)
		SELECT id FROM upd
	`, submissionID).Scan(&marked)
	if err != nil || marked == "" {
		return // not completed yet OR already sent
	}

	// Notify the webhooks of the organization (best-effort).
	h.sendSubmissionWebhook(ctx, submissionID, models.EventSubmissionCompleted)

	// Ensure the completed PDF exists (cached).
	_, _ = h.completedDoc.EnsureCompletedPDF(ctx, submissionID)

	// Send notifications (best-effort) to all submitters with provided contact info.
	rows, err := h.pool.Query(ctx, `
		SELECT COALESCE(email, ''), COALESCE(phone, ''), slug
		FROM submitter
		WHERE submission_id = $1
	`, submissionID)
	if err != nil {
		return
	}
	// Collect first: an open result set holds a pool connection, and sending is slow.
	recipients, err := pgx.CollectRows(rows, pgx.RowToStructByPos[struct{ Email, Phone, Slug string }])
	if err != nil {
		log.Warn().Err(err).Str("submission_id", submissionID).Msg("Failed to read completion recipients")
		return
	}

	for _, r := range recipients {
		email, phone, slug := r.Email, r.Phone, r.Slug
		downloadURL := config.Data().AppLink("/s/" + slug) // the page of the signer has the button

		if strings.TrimSpace(email) != "" && h.notificationSvc != nil && h.notificationSvc.CanSend(models.NotificationTypeEmail) {
			n := &models.Notification{
				ID:        uuid.NewString(),
				Type:      models.NotificationTypeEmail,
				Recipient: email,
				Subject:   "Completed document",
				Body:      fmt.Sprintf("The completed document is ready.\n\nDownload: %s\n", downloadURL),
				Context:   map[string]any{},
			}
			if err := h.notificationSvc.Send(n); err != nil {
				log.Warn().Err(err).Str("email", email).Msg("Failed to send completion email")
			}
		}

		if strings.TrimSpace(phone) != "" && h.notificationSvc != nil && h.notificationSvc.CanSend(models.NotificationTypeSMS) {
			n := &models.Notification{
				ID:        uuid.NewString(),
				Type:      models.NotificationTypeSMS,
				Recipient: phone,
				Body:      fmt.Sprintf("Your document is completed. Download: %s", downloadURL),
				Context:   map[string]any{},
			}
			if err := h.notificationSvc.Send(n); err != nil {
				log.Warn().Err(err).Str("phone", phone).Msg("Failed to send completion SMS")
			}
		}
	}
}

// sendSubmissionWebhook delivers a submission event to the webhooks of its organization.
func (h *PublicSigningHandler) sendSubmissionWebhook(ctx context.Context, submissionID, eventType string) {
	if h.webhooks == nil {
		return
	}

	var organizationID string
	err := h.pool.QueryRow(ctx, `SELECT organization_id FROM submission WHERE id = $1`, submissionID).Scan(&organizationID)
	if err != nil {
		return
	}

	h.webhooks.SendEvent(ctx, organizationID, &models.WebhookEvent{
		Type:      eventType,
		Timestamp: time.Now(),
		Data:      map[string]any{"submission_id": submissionID},
	})
}
