package handlers

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/gofiber/fiber/v3"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/rs/zerolog/log"

	"github.com/shurco/gosign/internal/jobs"
	"github.com/shurco/gosign/internal/mail"
	"github.com/shurco/gosign/internal/models"
	"github.com/shurco/gosign/internal/queries"
	"github.com/shurco/gosign/internal/services"
	"github.com/shurco/gosign/pkg/geolocation"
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
	completedDoc    *services.CompletedDocumentBuilder
	geolocationSvc  GeoLocator
	webhooks        WebhookSender
}

func NewPublicSigningHandler(
	pool *pgxpool.Pool,
	templateQueries *queries.TemplateQueries,
	completedDoc *services.CompletedDocumentBuilder,
	geolocationSvc GeoLocator,
	webhooks WebhookSender,
) *PublicSigningHandler {
	return &PublicSigningHandler{
		pool:            pool,
		templateQueries: templateQueries,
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

// refusal answers a request whose UPDATE found no signer: 409 if the signing is finished, else 404.
func (h *PublicSigningHandler) refusal(c fiber.Ctx, slug, notFound string) error {
	var unfinished bool
	err := h.pool.QueryRow(c.Context(), `SELECT `+queries.UnfinishedSignerSQL+` FROM submitter s WHERE s.slug = $1`, slug).Scan(&unfinished)
	if err == nil && !unfinished {
		return webutil.Response(c, fiber.StatusConflict, "The document is already completed, declined or expired", nil)
	}
	return webutil.Response(c, fiber.StatusNotFound, notFound, nil)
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
	clientIP := c.IP()
	_, _ = h.pool.Exec(c.Context(), `
		WITH upd AS (
			UPDATE submitter s
			SET opened_at = COALESCE(s.opened_at, NOW()),
			    status = 'opened',
			    updated_at = NOW(),
			    ip = COALESCE(s.ip, $2::inet)
			WHERE s.slug = $1 AND `+queries.UnfinishedSignerSQL+`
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

// UpdateSubmitter stores the name and the address of the signer and emails the link.
// @Summary Update submitter info
// @Description Stores the name and the address of the signer. The signer gets the link by email if the server can send it.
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
	sendEmail := canSend(mail.Ready(ctx))
	err := pgx.BeginFunc(ctx, h.pool, func(tx pgx.Tx) error {
		var newAddressAt *time.Time
		job := jobs.Mail{Template: "invitation"}
		err := tx.QueryRow(ctx, `
			UPDATE submitter s
			SET name = $2,
			    email = $3,
			    updated_at = NOW()
			FROM submission doc
			WHERE s.slug = $1 AND doc.id = s.submission_id
			  AND (COALESCE(s.name, '') = '' OR COALESCE(s.email, '') = '')
			  AND `+queries.UnfinishedSignerSQL+`
			RETURNING s.id, doc.organization_id, CASE WHEN old.email IS DISTINCT FROM s.email THEN s.updated_at END
		`, slug, req.Name, req.Email).Scan(&job.SignerID, &job.OrgID, &newAddressAt)
		if err != nil || !sendEmail {
			return err
		}
		if newAddressAt != nil {
			job.NewAddressAt = *newAddressAt
		}
		return jobs.Enqueue(ctx, tx, jobs.KindMail, job, time.Time{})
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return h.refusal(c, slug, "Submitter not found or already has email/name")
	}
	if err != nil {
		log.Warn().Err(err).Msg("Failed to update submitter")
		return webutil.Response(c, fiber.StatusInternalServerError, "Failed to update submitter", nil)
	}

	return webutil.Response(c, fiber.StatusOK, "updated", map[string]any{"slug": slug})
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

	clientIP := c.IP()
	tag, err := h.pool.Exec(c.Context(), `
		WITH upd AS (
			UPDATE submitter s
			SET metadata = COALESCE(s.metadata, '{}'::jsonb) || jsonb_build_object('decline_reason', NULLIF($2, '')),
			    status = 'declined',
			    declined_at = NOW(),
			    updated_at = NOW()
			WHERE s.slug = $1 AND `+queries.UnfinishedSignerSQL+`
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
