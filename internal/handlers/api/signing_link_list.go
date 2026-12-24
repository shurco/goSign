package api

import (
	"encoding/json"
	"strconv"

	"github.com/gofiber/fiber/v3"

	"github.com/shurco/gosign/internal/authz"
	"github.com/shurco/gosign/internal/config"
	"github.com/shurco/gosign/pkg/utils/webutil"
)

type ListSigningLinksItem struct {
	SubmissionID   string                 `json:"submission_id"`
	TemplateID     string                 `json:"template_id"`
	TemplateName   string                 `json:"template_name"`
	CreatedAt      string                 `json:"created_at"`
	Status         string                 `json:"status"`
	CompletedCount int                    `json:"completed_count"`
	TotalCount     int                    `json:"total_count"`
	Submitters     []map[string]any       `json:"submitters"`
	Links          []CreatedSubmitterLink `json:"links"`
}

// List returns submissions created via direct-link flow, including signer status and links.
// @Summary List direct-link signings
// @Description Returns direct-link submissions created by the current user, including per-submitters' status and generated signing links.
// @Tags signing-links
// @Produce json
// @Param page query int false "Page number" default(1)
// @Param page_size query int false "Page size" default(20)
// @Success 200 {object} map[string]any
// @Router /v1/signing-links [get]
func (h *SigningLinkHandler) List(c fiber.Ctx) error {
	page := 1
	if raw := c.Query("page"); raw != "" {
		if v, err := strconv.Atoi(raw); err == nil {
			page = v
		}
	}
	pageSize := 20
	if raw := c.Query("page_size"); raw != "" {
		if v, err := strconv.Atoi(raw); err == nil {
			pageSize = v
		}
	}
	if page < 1 {
		page = 1
	}
	if pageSize <= 0 {
		pageSize = 20
	}
	if pageSize > 100 {
		pageSize = 100
	}
	offset := (page - 1) * pageSize

	rows, err := h.pool.Query(c.Context(), `
		SELECT
			sub.id AS submission_id,
			sub.template_id,
			COALESCE(t.name, '') AS template_name,
			sub.created_at::text AS created_at,
			CASE
				WHEN bool_and(COALESCE(s.status, 'pending') = 'completed') THEN 'completed'
				WHEN bool_or(COALESCE(s.status, 'pending') = 'declined') THEN 'declined'
				WHEN bool_or(COALESCE(s.status, 'pending') = 'opened')
					OR sum(CASE WHEN COALESCE(s.status, 'pending') = 'completed' THEN 1 ELSE 0 END) > 0
					THEN 'in_progress'
				ELSE 'pending'
			END AS status,
			sum(CASE WHEN COALESCE(s.status, 'pending') = 'completed' THEN 1 ELSE 0 END)::int AS completed_count,
			count(*)::int AS total_count,
			jsonb_agg(
				jsonb_build_object(
					'id', s.id,
					'name', COALESCE(s.name, ''),
					'email', COALESCE(s.email, ''),
					'phone', COALESCE(s.phone, ''),
					'slug', s.slug,
					'status', COALESCE(s.status, 'pending'),
					'completed_at', CASE WHEN s.completed_at IS NULL THEN NULL ELSE s.completed_at::text END
				)
				ORDER BY s.created_at ASC
			) AS submitters
		FROM submission sub
		JOIN template t ON t.id = sub.template_id
		JOIN submitter s ON s.submission_id = sub.id
		WHERE sub.created_by_user_id = NULLIF($1, '')::uuid
		  AND COALESCE(sub.source, '') = 'direct_link'
		GROUP BY sub.id, sub.template_id, t.name, sub.created_at
		ORDER BY sub.created_at DESC
		LIMIT $2 OFFSET $3
	`, authz.From(c).UserID, pageSize, offset)
	if err != nil {
		return webutil.Response(c, fiber.StatusInternalServerError, "Failed to load signings", nil)
	}
	defer rows.Close()

	items := make([]ListSigningLinksItem, 0)
	for rows.Next() {
		var (
			submissionID   string
			templateID     string
			templateName   string
			createdAt      string
			status         string
			completedCount int
			totalCount     int
			submittersJSON []byte
		)
		if err := rows.Scan(&submissionID, &templateID, &templateName, &createdAt, &status, &completedCount, &totalCount, &submittersJSON); err != nil {
			return webutil.Response(c, fiber.StatusInternalServerError, "Failed to parse signings", nil)
		}

		var submitters []map[string]any
		_ = json.Unmarshal(submittersJSON, &submitters)

		links := make([]CreatedSubmitterLink, 0, len(submitters))
		for _, s := range submitters {
			slug, _ := s["slug"].(string)
			id, _ := s["id"].(string)
			if slug == "" {
				continue
			}
			links = append(links, CreatedSubmitterLink{
				SubmitterID: id,
				Slug:        slug,
				DirectURL:   config.Data().AppLink("/s/" + slug),
			})
		}

		items = append(items, ListSigningLinksItem{
			SubmissionID:   submissionID,
			TemplateID:     templateID,
			TemplateName:   templateName,
			CreatedAt:      createdAt,
			Status:         status,
			CompletedCount: completedCount,
			TotalCount:     totalCount,
			Submitters:     submitters,
			Links:          links,
		})
	}

	return webutil.Response(c, fiber.StatusOK, "signing_links", map[string]any{
		"items":     items,
		"page":      page,
		"page_size": pageSize,
	})
}
