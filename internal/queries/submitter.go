package queries

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/shurco/gosign/internal/models"
)

const submitterSelectSQL = `
	SELECT
		s.id,
		s.submission_id,
		COALESCE(s.name, ''),
		COALESCE(s.email, ''),
		COALESCE(s.phone, ''),
		s.slug,
		COALESCE(s.status, 'pending'),
		s.sented_at,
		s.opened_at,
		s.completed_at,
		s.declined_at,
		COALESCE(s.metadata, '{}'::jsonb),
		s.created_at,
		s.updated_at
	FROM submitter s`

// ofOrganizationSQL keeps the signers of the documents of the organization in $1.
const ofOrganizationSQL = `
	JOIN submission d ON d.id = s.submission_id AND d.organization_id = $1`

func scanSubmitterRow(row pgx.Row) (*models.Submitter, error) {
	var (
		submitter   models.Submitter
		status      string
		metadataRaw []byte
	)
	if err := row.Scan(
		&submitter.ID,
		&submitter.SubmissionID,
		&submitter.Name,
		&submitter.Email,
		&submitter.Phone,
		&submitter.Slug,
		&status,
		&submitter.SentAt,
		&submitter.OpenedAt,
		&submitter.CompletedAt,
		&submitter.DeclinedAt,
		&metadataRaw,
		&submitter.CreatedAt,
		&submitter.UpdatedAt,
	); err != nil {
		return nil, err
	}

	submitter.Status = models.SubmitterStatus(status)
	if len(metadataRaw) > 0 {
		if err := json.Unmarshal(metadataRaw, &submitter.Metadata); err != nil {
			return nil, fmt.Errorf("queries: unmarshal submitter metadata: %w", err)
		}
	}
	submitter.Order = submitterOrderFromMetadata(submitter.Metadata)
	return &submitter, nil
}

func submitterOrderFromMetadata(metadata map[string]any) int {
	if metadata == nil {
		return 0
	}
	switch v := metadata["order"].(type) {
	case float64:
		return int(v)
	case int:
		return v
	case int64:
		return int(v)
	default:
		return 0
	}
}

// CreateSubmitter adds a signer to a document of the organization
func (r *SubmissionRepository) CreateSubmitter(ctx context.Context, orgID string, submitter *models.Submitter) error {
	meta := submitter.Metadata
	if meta == nil {
		meta = make(map[string]any)
	}
	meta["order"] = submitter.Order

	metadataJSON, err := json.Marshal(meta)
	if err != nil {
		return fmt.Errorf("queries: create submitter: %w", err)
	}

	status := submitter.Status
	if status == "" {
		status = models.SubmitterStatusPending
	}

	err = changeOne(ctx, r.pool, `
		INSERT INTO submitter (
			id, submission_id, name, email, phone, slug, status, metadata, created_at, updated_at
		)
		SELECT
			$1, d.id, NULLIF($3, ''), NULLIF($4, ''), NULLIF($5, ''),
			$6, $7, $8::jsonb, $9, $10
		FROM submission d
		WHERE d.id = $2 AND d.organization_id = $11
	`, submitter.ID, submitter.SubmissionID, submitter.Name, submitter.Email, submitter.Phone,
		submitter.Slug, string(status), string(metadataJSON), submitter.CreatedAt, submitter.UpdatedAt, orgID)
	if err != nil {
		return fmt.Errorf("queries: create submitter: %w", err)
	}

	return nil
}

// GetSubmitters returns submitters for a submission ordered by signing order
func (r *SubmissionRepository) GetSubmitters(ctx context.Context, orgID, submissionID string) ([]*models.Submitter, error) {
	rows, err := r.pool.Query(ctx, submitterSelectSQL+ofOrganizationSQL+`
		WHERE s.submission_id = $2
		ORDER BY (s.metadata->>'order')::int NULLS LAST, s.created_at
	`, orgID, submissionID)
	if err != nil {
		return nil, fmt.Errorf("queries: get submitters: %w", err)
	}
	defer rows.Close()

	return collectSubmitters(rows, "get submitters")
}

// GetSubmittersByOrder returns submitters matching a signing order
func (r *SubmissionRepository) GetSubmittersByOrder(ctx context.Context, orgID, submissionID string, order int) ([]*models.Submitter, error) {
	rows, err := r.pool.Query(ctx, submitterSelectSQL+ofOrganizationSQL+`
		WHERE s.submission_id = $2
		  AND COALESCE((s.metadata->>'order')::int, 0) = $3
		ORDER BY s.created_at
	`, orgID, submissionID, order)
	if err != nil {
		return nil, fmt.Errorf("queries: get submitters by order: %w", err)
	}
	defer rows.Close()

	return collectSubmitters(rows, "get submitters by order")
}

// GetSubmitter returns a submitter by id
func (r *SubmissionRepository) GetSubmitter(ctx context.Context, orgID, id string) (*models.Submitter, error) {
	row := r.pool.QueryRow(ctx, submitterSelectSQL+ofOrganizationSQL+` WHERE s.id = $2`, orgID, id)
	submitter, err := scanSubmitterRow(row)
	if err != nil {
		return nil, fmt.Errorf("queries: get submitter: %w", err)
	}
	return submitter, nil
}

// GetSubmitterBySlug returns a submitter by signing slug
func (r *SubmissionRepository) GetSubmitterBySlug(ctx context.Context, slug string) (*models.Submitter, error) {
	row := r.pool.QueryRow(ctx, submitterSelectSQL+` WHERE s.slug = $1`, slug)
	submitter, err := scanSubmitterRow(row)
	if err != nil {
		return nil, fmt.Errorf("queries: get submitter by slug: %w", err)
	}
	return submitter, nil
}

// UpdateSubmitterStatus updates submitter status and the time of the signature or the refusal
func (r *SubmissionRepository) UpdateSubmitterStatus(ctx context.Context, orgID, id string, status models.SubmitterStatus) error {
	err := changeOne(ctx, r.pool, `
		UPDATE submitter s
		SET
			status = $3::text,
			completed_at = CASE WHEN $3::text = 'completed' THEN NOW() ELSE s.completed_at END,
			declined_at = CASE WHEN $3::text = 'declined' THEN NOW() ELSE s.declined_at END,
			updated_at = NOW()
		FROM submission d
		WHERE s.id = $1 AND d.id = s.submission_id AND d.organization_id = $2
	`, id, orgID, string(status))
	if err != nil {
		return fmt.Errorf("queries: update submitter status: %w", err)
	}

	return nil
}

// UpdateSubmitterMetadata replaces the metadata of a signer, which holds the answers
func (r *SubmissionRepository) UpdateSubmitterMetadata(ctx context.Context, orgID, id string, metadata map[string]any) error {
	err := changeOne(ctx, r.pool, `
		UPDATE submitter s
		SET metadata = $3, updated_at = NOW()
		FROM submission d
		WHERE s.id = $1 AND d.id = s.submission_id AND d.organization_id = $2
	`, id, orgID, metadata)
	if err != nil {
		return fmt.Errorf("queries: update submitter metadata: %w", err)
	}

	return nil
}

func collectSubmitters(rows pgx.Rows, op string) ([]*models.Submitter, error) {
	var submitters []*models.Submitter
	for rows.Next() {
		submitter, err := scanSubmitterRow(rows)
		if err != nil {
			return nil, fmt.Errorf("queries: %s: %w", op, err)
		}
		submitters = append(submitters, submitter)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("queries: %s: %w", op, err)
	}
	return submitters, nil
}
