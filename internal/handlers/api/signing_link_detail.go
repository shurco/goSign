package api

import (
	"encoding/json"

	"github.com/gofiber/fiber/v3"

	"github.com/shurco/gosign/internal/authz"
	"github.com/shurco/gosign/internal/config"
	"github.com/shurco/gosign/pkg/utils/webutil"
)

type SigningLinkDetail struct {
	SubmissionID    string                 `json:"submission_id"`
	TemplateID      string                 `json:"template_id"`
	TemplateName    string                 `json:"template_name"`
	CreatedAt       string                 `json:"created_at"`
	CreatedIP       string                 `json:"created_ip,omitempty"`
	Status          string                 `json:"status"`
	CompletedCount  int                    `json:"completed_count"`
	TotalCount      int                    `json:"total_count"`
	Submitters      []map[string]any       `json:"submitters"`
	Links           []CreatedSubmitterLink `json:"links"`
	DeclineEvents   []map[string]any       `json:"decline_events,omitempty"`
	OpenedEvents    []map[string]any       `json:"opened_events,omitempty"`
	CompletedEvents []map[string]any       `json:"completed_events,omitempty"`
}

// Get returns a single signing (submission) with signer details.
// It is used by the UI when opening a "status history" page.
//
// Access control:
// - only submissions of the organization the request works in.
//
// @Summary Get direct-link signing details
// @Description Returns detailed status and event history for a specific direct-link submission. Access is limited to submissions created by the user (or organization-scoped templates when in org context).
// @Tags signing-links
// @Produce json
// @Param submission_id path string true "Submission ID"
// @Success 200 {object} map[string]any
// @Router /v1/signing-links/{submission_id} [get]
func (h *SigningLinkHandler) Get(c fiber.Ctx) error {
	submissionID := c.Params("submission_id")
	if submissionID == "" {
		return webutil.Response(c, fiber.StatusBadRequest, "submission_id is required", nil)
	}

	if h.pool == nil {
		return webutil.Response(c, fiber.StatusInternalServerError, "Signing links service not initialized", nil)
	}

	var (
		templateID     string
		templateName   string
		createdAt      string
		createdIP      *string
		status         string
		completedCount int
		totalCount     int
		submittersJSON []byte
	)

	detailQuery := `
		SELECT
			sub.id AS submission_id,
			sub.template_id,
			COALESCE(t.name, '') AS template_name,
			sub.created_at::text AS created_at,
			host(created_event.ip) AS created_ip,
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
					'created_at', s.created_at::text,
					'opened_at', CASE WHEN s.opened_at IS NULL THEN NULL ELSE s.opened_at::text END,
					'opened_ip', host(opened_event.ip),
					'opened_location', CASE 
						WHEN s.metadata->'location'->>'full' IS NOT NULL THEN s.metadata->'location'->>'full'
						WHEN s.metadata->>'location' IS NOT NULL AND jsonb_typeof(s.metadata->'location') = 'string' THEN s.metadata->>'location'
						ELSE NULL
					END,
					'completed_at', CASE WHEN s.completed_at IS NULL THEN NULL ELSE s.completed_at::text END,
					'completed_ip', host(completed_event.ip),
					'completed_location', CASE 
						WHEN s.metadata->'location'->>'full' IS NOT NULL THEN s.metadata->'location'->>'full'
						WHEN s.metadata->>'location' IS NOT NULL AND jsonb_typeof(s.metadata->'location') = 'string' THEN s.metadata->>'location'
						ELSE NULL
					END,
					'declined_at', CASE WHEN s.declined_at IS NULL THEN NULL ELSE s.declined_at::text END,
					'declined_ip', host(declined_event.ip),
					'declined_location', CASE 
						WHEN s.metadata->'location'->>'full' IS NOT NULL THEN s.metadata->'location'->>'full'
						WHEN s.metadata->>'location' IS NOT NULL AND jsonb_typeof(s.metadata->'location') = 'string' THEN s.metadata->>'location'
						ELSE NULL
					END,
					'decline_reason', s.metadata->>'decline_reason'
				)
				ORDER BY s.created_at ASC
			) AS submitters
		FROM submission sub
		JOIN template t ON t.id = sub.template_id
		JOIN submitter s ON s.submission_id = sub.id
		LEFT JOIN event created_event ON created_event.type = 'submission.created'
			AND created_event.resource_type = 'submission'
			AND created_event.resource_id = sub.id
		LEFT JOIN LATERAL (
			SELECT e.ip FROM event e
			WHERE e.type = 'submitter.opened' AND e.resource_type = 'submission' AND e.resource_id = sub.id AND e.metadata_json->>'submitter_id' = s.id::text
			ORDER BY e.created_at DESC LIMIT 1
		) opened_event ON true
		LEFT JOIN LATERAL (
			SELECT e.ip FROM event e
			WHERE e.type = 'submitter.completed' AND e.resource_type = 'submission' AND e.resource_id = sub.id AND e.metadata_json->>'submitter_id' = s.id::text
			ORDER BY e.created_at DESC LIMIT 1
		) completed_event ON true
		LEFT JOIN LATERAL (
			SELECT e.ip FROM event e
			WHERE e.type = 'submitter.declined' AND e.resource_type = 'submission' AND e.resource_id = sub.id AND e.metadata_json->>'submitter_id' = s.id::text
			ORDER BY e.created_at DESC LIMIT 1
		) declined_event ON true
		WHERE sub.id = $1
		  AND COALESCE(sub.source, '') = 'direct_link'
		  AND sub.organization_id = $2
		GROUP BY sub.id, sub.template_id, t.name, sub.created_at, created_event.ip
		LIMIT 1`

	err := h.pool.QueryRow(c.Context(), detailQuery, submissionID, authz.From(c).OrgID).
		Scan(&submissionID, &templateID, &templateName, &createdAt, &createdIP, &status, &completedCount, &totalCount, &submittersJSON)
	if err != nil {
		return webutil.Response(c, fiber.StatusNotFound, "Signing not found", nil)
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

	openedEvents := h.querySubmitterEvents(c, submissionID, "submitter.opened", false)
	completedEvents := h.querySubmitterEvents(c, submissionID, "submitter.completed", false)
	declineEvents := h.querySubmitterEvents(c, submissionID, "submitter.declined", true)

	createdIPStr := ""
	if createdIP != nil {
		createdIPStr = *createdIP
	}
	detail := SigningLinkDetail{
		SubmissionID:    submissionID,
		TemplateID:      templateID,
		TemplateName:    templateName,
		CreatedAt:       createdAt,
		CreatedIP:       createdIPStr,
		Status:          status,
		CompletedCount:  completedCount,
		TotalCount:      totalCount,
		Submitters:      submitters,
		Links:           links,
		DeclineEvents:   declineEvents,
		OpenedEvents:    openedEvents,
		CompletedEvents: completedEvents,
	}
	return webutil.Response(c, fiber.StatusOK, "signing_link", detail)
}

// querySubmitterEvents fetches event rows for a given submission and event type.
// When includeReason is true, a "reason" field from metadata_json is also extracted.
func (h *SigningLinkHandler) querySubmitterEvents(c fiber.Ctx, submissionID, eventType string, includeReason bool) []map[string]any {
	results := make([]map[string]any, 0)

	query := `
		SELECT e.created_at::text, e.metadata_json->>'submitter_id', COALESCE(s.name, ''), host(e.ip)` +
		func() string {
			if includeReason {
				return `, e.metadata_json->>'reason'`
			}
			return ``
		}() + `
		FROM event e
		LEFT JOIN submitter s ON s.id = (e.metadata_json->>'submitter_id')::uuid AND s.submission_id = $1::uuid
		WHERE e.type = $2 AND e.resource_type = 'submission' AND e.resource_id = $1::uuid
		ORDER BY e.created_at ASC`

	rows, err := h.pool.Query(c.Context(), query, submissionID, eventType)
	if err != nil {
		return results
	}
	defer rows.Close()

	for rows.Next() {
		var at, subID, name string
		var ip *string

		if includeReason {
			var reason *string
			if rows.Scan(&at, &subID, &name, &ip, &reason) != nil {
				continue
			}
			reasonStr := ""
			if reason != nil {
				reasonStr = *reason
			}
			results = append(results, map[string]any{
				"at": at, "submitter_id": subID, "submitter_name": name,
				"ip": derefStr(ip), "reason": reasonStr,
			})
		} else {
			if rows.Scan(&at, &subID, &name, &ip) != nil {
				continue
			}
			results = append(results, map[string]any{
				"at": at, "submitter_id": subID, "submitter_name": name,
				"ip": derefStr(ip),
			})
		}
	}
	return results
}

func derefStr(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}
