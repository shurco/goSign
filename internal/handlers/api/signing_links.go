package api

import (
	"encoding/json"
	"fmt"

	"github.com/gofiber/fiber/v3"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/shurco/gosign/internal/authz"
	"github.com/shurco/gosign/internal/config"
	"github.com/shurco/gosign/internal/queries"
	"github.com/shurco/gosign/internal/services"
	"github.com/shurco/gosign/pkg/utils/webutil"
)

// SigningLinkHandler creates "direct link" signing flows (no email required).
// It is intentionally separate from generic CRUD because it needs to create
// both a submission and its submitter(s) and return the public signing URL.
type SigningLinkHandler struct {
	pool            *pgxpool.Pool
	templateQueries *queries.TemplateQueries
	completedDoc    *services.CompletedDocumentBuilder
}

func NewSigningLinkHandler(pool *pgxpool.Pool, templateQueries *queries.TemplateQueries, completedDoc *services.CompletedDocumentBuilder) *SigningLinkHandler {
	return &SigningLinkHandler{
		pool:            pool,
		templateQueries: templateQueries,
		completedDoc:    completedDoc,
	}
}

type SubmitterInput struct {
	Name  string `json:"name,omitempty"`
	Email string `json:"email,omitempty"`
	Phone string `json:"phone,omitempty"`
}

type CreateSigningLinkRequest struct {
	TemplateID string `json:"template_id" validate:"required"`

	// Submitters count must match template submitters count.
	Submitters []SubmitterInput `json:"submitters" validate:"required,min=1"`

	// SigningMode: "sequential" or "parallel". Default "sequential".
	SigningMode string `json:"signing_mode,omitempty"`

	// Optional locale for the submission (used by i18n).
	Locale string `json:"locale,omitempty"`
}

type CreatedSubmitterLink struct {
	SubmitterID string `json:"submitter_id"`
	Slug        string `json:"slug"`
	DirectURL   string `json:"direct_url"` // absolute when GOSIGN_APP_URL is set, else "/s/:slug"
}

type CreateSigningLinkResponse struct {
	SubmissionID string                 `json:"submission_id"`
	TemplateID   string                 `json:"template_id"`
	Links        []CreatedSubmitterLink `json:"links"`
}

// Create creates a new submission and N submitters (defined by template), and returns public signing URLs.
//
// @Summary Create direct signing link
// @Description Creates a submission without sending email and returns a unique signing link
// @Tags signing-links
// @Accept json
// @Produce json
// @Param body body CreateSigningLinkRequest true "Create signing link request"
// @Success 201 {object} map[string]any
// @Failure 400 {object} map[string]any
// @Failure 500 {object} map[string]any
// @Router /v1/signing-links [post]
func (h *SigningLinkHandler) Create(c fiber.Ctx) error {
	var req CreateSigningLinkRequest
	if err := parseAndValidateJSON(c, &req); err != nil {
		return err
	}

	ctx := c.Context()
	principal := authz.From(c)

	// Enforce signer count based on template definition.
	if h.templateQueries == nil {
		return webutil.Response(c, fiber.StatusInternalServerError, "Template queries not initialized", nil)
	}
	tpl, err := h.templateQueries.Template(ctx, principal.OrgID, req.TemplateID)
	if err != nil || tpl == nil {
		return webutil.Response(c, fiber.StatusNotFound, "Template not found", nil)
	}
	if len(tpl.Submitters) == 0 {
		return webutil.Response(c, fiber.StatusBadRequest, "Template has no submitters configured", nil)
	}
	if len(req.Submitters) != len(tpl.Submitters) {
		return webutil.Response(
			c,
			fiber.StatusBadRequest,
			fmt.Sprintf("Invalid submitters count: expected %d, got %d", len(tpl.Submitters), len(req.Submitters)),
			nil,
		)
	}

	tx, err := h.pool.Begin(ctx)
	if err != nil {
		return webutil.Response(c, fiber.StatusInternalServerError, "Failed to create signing link", nil)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	submissionID := uuid.NewString()
	submissionSlug := uuid.NewString()
	submittersOrder := "0"
	source := "direct_link"

	signingMode := req.SigningMode
	if signingMode != "sequential" && signingMode != "parallel" {
		signingMode = "sequential"
	}
	preferencesJSON := fmt.Sprintf(`{"signing_mode": %q}`, signingMode)

	// Note: DB schema uses created_by_user_id and requires slug/source/submitters_order.
	// Signing mode is stored in preferences for use by sequential/parallel flows.
	if req.Locale != "" {
		_, err = tx.Exec(ctx, `
			INSERT INTO submission (id, template_id, created_by_user_id, slug, source, submitters_order, locale, preferences, organization_id)
			VALUES ($1, $2, NULLIF($3, '')::uuid, $4, $5, $6, $7, $8::jsonb, $9)
		`, submissionID, req.TemplateID, principal.UserID, submissionSlug, source, submittersOrder, req.Locale, preferencesJSON, principal.OrgID)
	} else {
		_, err = tx.Exec(ctx, `
			INSERT INTO submission (id, template_id, created_by_user_id, slug, source, submitters_order, preferences, organization_id)
			VALUES ($1, $2, NULLIF($3, '')::uuid, $4, $5, $6, $7::jsonb, $8)
		`, submissionID, req.TemplateID, principal.UserID, submissionSlug, source, submittersOrder, preferencesJSON, principal.OrgID)
	}
	if err != nil {
		return webutil.Response(c, fiber.StatusBadRequest, fmt.Sprintf("Failed to create submission: %v", err), nil)
	}

	links := make([]CreatedSubmitterLink, 0, len(req.Submitters))
	for i, s := range req.Submitters {
		submitterID := uuid.NewString()
		submitterSlug := uuid.NewString()

		meta := map[string]any{
			"template_submitter_id": tpl.Submitters[i].ID,
			"order":                 i,
		}
		metaJSON, _ := json.Marshal(meta)

		_, err = tx.Exec(ctx, `
			INSERT INTO submitter (id, submission_id, name, email, phone, slug, metadata)
			VALUES ($1, $2, NULLIF($3, ''), NULLIF($4, ''), NULLIF($5, ''), $6, $7::jsonb)
		`, submitterID, submissionID, s.Name, s.Email, s.Phone, submitterSlug, string(metaJSON))
		if err != nil {
			return webutil.Response(c, fiber.StatusBadRequest, fmt.Sprintf("Failed to create submitter: %v", err), nil)
		}

		links = append(links, CreatedSubmitterLink{
			SubmitterID: submitterID,
			Slug:        submitterSlug,
			DirectURL:   config.Data().AppLink("/s/" + submitterSlug),
		})
	}

	// Record event for dashboard timeline (best-effort; in the same tx).
	clientIP := webutil.ClientIP(c)
	_, _ = tx.Exec(ctx, `
		INSERT INTO event (id, type, actor_id, resource_type, resource_id, metadata_json, ip, created_at)
		VALUES (gen_random_uuid(), 'submission.created', NULLIF($1, '')::uuid, 'submission', $2, '{}'::jsonb, $3::inet, NOW())
	`, principal.UserID, submissionID, clientIP)

	if err := tx.Commit(ctx); err != nil {
		return webutil.Response(c, fiber.StatusInternalServerError, "Failed to create signing link", nil)
	}

	resp := CreateSigningLinkResponse{
		SubmissionID: submissionID,
		TemplateID:   req.TemplateID,
		Links:        links,
	}
	return webutil.Response(c, fiber.StatusCreated, "signing_link_created", resp)
}

// parseAndValidateJSON is a small helper to keep handler code minimal.
func parseAndValidateJSON(c fiber.Ctx, v any) error {
	if err := c.Bind().JSON(v); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "Invalid request body")
	}
	if err := webutil.ValidateStruct(v); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, err.Error())
	}
	return nil
}
