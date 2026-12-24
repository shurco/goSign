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

// CreateSubmitter inserts a submitter row
func (r *SubmissionRepository) CreateSubmitter(ctx context.Context, submitter *models.Submitter) error {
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

	_, err = r.pool.Exec(ctx, `
		INSERT INTO submitter (
			id, submission_id, name, email, phone, slug, status, metadata, created_at, updated_at
		)
		VALUES (
			$1, $2, NULLIF($3, ''), NULLIF($4, ''), NULLIF($5, ''),
			$6, $7, $8::jsonb, $9, $10
		)
	`, submitter.ID, submitter.SubmissionID, submitter.Name, submitter.Email, submitter.Phone,
		submitter.Slug, string(status), string(metadataJSON), submitter.CreatedAt, submitter.UpdatedAt)
	if err != nil {
		return fmt.Errorf("queries: create submitter: %w", err)
	}

	return nil
}

// GetSubmitters returns submitters for a submission ordered by signing order
func (r *SubmissionRepository) GetSubmitters(ctx context.Context, submissionID string) ([]*models.Submitter, error) {
	rows, err := r.pool.Query(ctx, submitterSelectSQL+`
		WHERE s.submission_id = $1
		ORDER BY (s.metadata->>'order')::int NULLS LAST, s.created_at
	`, submissionID)
	if err != nil {
		return nil, fmt.Errorf("queries: get submitters: %w", err)
	}
	defer rows.Close()

	return collectSubmitters(rows, "get submitters")
}

// GetSubmittersByOrder returns submitters matching a signing order
func (r *SubmissionRepository) GetSubmittersByOrder(ctx context.Context, submissionID string, order int) ([]*models.Submitter, error) {
	rows, err := r.pool.Query(ctx, submitterSelectSQL+`
		WHERE s.submission_id = $1
		  AND COALESCE((s.metadata->>'order')::int, 0) = $2
		ORDER BY s.created_at
	`, submissionID, order)
	if err != nil {
		return nil, fmt.Errorf("queries: get submitters by order: %w", err)
	}
	defer rows.Close()

	return collectSubmitters(rows, "get submitters by order")
}

// GetSubmitter returns a submitter by id
func (r *SubmissionRepository) GetSubmitter(ctx context.Context, id string) (*models.Submitter, error) {
	row := r.pool.QueryRow(ctx, submitterSelectSQL+` WHERE s.id = $1`, id)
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

// UpdateSubmitterStatus updates submitter status and related timestamps
func (r *SubmissionRepository) UpdateSubmitterStatus(ctx context.Context, id string, status models.SubmitterStatus) error {
	_, err := r.pool.Exec(ctx, `
		UPDATE submitter
		SET
			status = $2,
			completed_at = CASE WHEN $2 = 'completed' THEN NOW() ELSE completed_at END,
			declined_at = CASE WHEN $2 = 'declined' THEN NOW() ELSE declined_at END,
			opened_at = CASE
				WHEN $2 = 'opened' THEN COALESCE(opened_at, NOW())
				ELSE opened_at
			END,
			sented_at = CASE
				WHEN $2 = 'opened' THEN COALESCE(sented_at, NOW())
				ELSE sented_at
			END,
			updated_at = NOW()
		WHERE id = $1
	`, id, string(status))
	if err != nil {
		return fmt.Errorf("queries: update submitter status: %w", err)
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
