package queries

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/shurco/gosign/internal/models"
	"github.com/shurco/gosign/internal/services/submission"
)

// SubmissionRepository implements submission.Repository interface.
// Its queries give pgx.ErrNoRows if the organization has no such document or signer.
type SubmissionRepository struct {
	db submissionDB
}

// submissionDB is the pool or a transaction.
type submissionDB interface {
	Querier
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	Begin(ctx context.Context) (pgx.Tx, error)
}

// NewSubmissionRepository creates a new submission repository
func NewSubmissionRepository(pool *pgxpool.Pool) *SubmissionRepository {
	return &SubmissionRepository{db: pool}
}

// InTx runs fn with a repository inside a transaction. An error of fn undoes everything.
func (r *SubmissionRepository) InTx(ctx context.Context, fn func(repo submission.Repository, tx pgx.Tx) error) error {
	return pgx.BeginFunc(ctx, r.db, func(tx pgx.Tx) error {
		return fn(&SubmissionRepository{db: tx}, tx)
	})
}

// CreateEvent stores an event of a document or a signer of the organization
func (r *SubmissionRepository) CreateEvent(ctx context.Context, orgID string, event *models.Event) error {
	metadataJSON, err := json.Marshal(event.Metadata)
	if err != nil {
		return fmt.Errorf("queries: create event: %w", err)
	}

	err = changeOne(ctx, r.db, `
		INSERT INTO event (id, type, actor_id, resource_type, resource_id, metadata_json, ip, created_at)
		SELECT $1, $2, NULLIF($3, '')::uuid, $4::text, $5::uuid, $6::jsonb, NULLIF($7, '')::inet, $8
		WHERE CASE $4::text
			WHEN 'submission' THEN EXISTS (SELECT 1 FROM submission WHERE id = $5::uuid AND organization_id = $9)
			WHEN 'submitter' THEN EXISTS (
				SELECT 1 FROM submitter s JOIN submission d ON d.id = s.submission_id
				WHERE s.id = $5::uuid AND d.organization_id = $9
			)
		END
	`, event.ID, event.Type, event.ActorID, event.ResourceType, event.ResourceID, string(metadataJSON), event.IP, event.CreatedAt, orgID)
	if err != nil {
		return fmt.Errorf("queries: create event: %w", err)
	}

	return nil
}

// CreateSubmission inserts a new submission row into the organization.
// The template must belong to the organization and not be archived.
func (r *SubmissionRepository) CreateSubmission(ctx context.Context, orgID string, sub *models.Submission) error {
	signingMode := sub.SigningMode
	if signingMode == "" {
		signingMode = models.SigningModeSequential
	}

	preferencesJSON, err := json.Marshal(map[string]string{
		"signing_mode": string(signingMode),
	})
	if err != nil {
		return fmt.Errorf("queries: create submission: %w", err)
	}

	slug := uuid.New().String()

	err = changeOne(ctx, r.db, `
		INSERT INTO submission (
			id, template_id, created_by_user_id, slug, source, submitters_order,
			locale, preferences, created_at, updated_at, organization_id
		)
		SELECT
			$1, t.id, NULLIF($3, '')::uuid, $4, 'api', '0',
			NULLIF($5, ''), $6::jsonb, $7, $8, t.organization_id
		FROM template t
		WHERE t.id = $2 AND t.organization_id = $9 AND t.archived_at IS NULL
	`, sub.ID, sub.TemplateID, sub.CreatedByID, slug, sub.Locale, string(preferencesJSON), sub.CreatedAt, sub.UpdatedAt, orgID)
	if err != nil {
		return fmt.Errorf("queries: create submission: %w", err)
	}

	return nil
}

// GetSubmission returns a submission with derived status and signing mode.
func (r *SubmissionRepository) GetSubmission(ctx context.Context, orgID, id string) (*models.Submission, error) {
	var (
		sub         models.Submission
		status      string
		signingMode string
	)
	err := r.db.QueryRow(ctx, `
		SELECT
			sub.id,
			sub.template_id,
			COALESCE((SELECT name FROM template WHERE id = sub.template_id), ''),
			COALESCE(sub.created_by_user_id::text, ''),
			sub.organization_id,
			COALESCE(sub.locale, ''),
			COALESCE(sub.preferences->>'signing_mode', 'sequential'),
			sub.created_at,
			sub.updated_at,
			CASE
				WHEN sub.archived_at IS NOT NULL THEN COALESCE(sub.preferences->>'state', 'cancelled')
				WHEN count(s.id) = 0 THEN 'draft'
				WHEN bool_and(COALESCE(s.status, 'pending') = 'completed') THEN 'completed'
				WHEN bool_or(COALESCE(s.status, 'pending') = 'declined') THEN 'cancelled'
				WHEN bool_or(COALESCE(s.status, 'pending') = 'opened')
					OR sum(CASE WHEN COALESCE(s.status, 'pending') = 'completed' THEN 1 ELSE 0 END) > 0
					THEN 'in_progress'
				ELSE 'pending'
			END AS status
		FROM submission sub
		LEFT JOIN submitter s ON s.submission_id = sub.id
		WHERE sub.id = $1 AND sub.organization_id = $2
		GROUP BY sub.id
	`, id, orgID).Scan(
		&sub.ID,
		&sub.TemplateID,
		&sub.TemplateName,
		&sub.CreatedByID,
		&sub.OrganizationID,
		&sub.Locale,
		&signingMode,
		&sub.CreatedAt,
		&sub.UpdatedAt,
		&status,
	)
	if err != nil {
		return nil, fmt.Errorf("queries: get submission: %w", err)
	}

	sub.Status = models.SubmissionStatus(status)
	sub.SigningMode = models.SigningMode(signingMode)
	return &sub, nil
}

// LockSubmission keeps the document as it is until the end of the transaction: nobody completes,
// expires or cancels it meanwhile. It tells whether the document is archived.
func (r *SubmissionRepository) LockSubmission(ctx context.Context, orgID, id string) (archived bool, err error) {
	err = r.db.QueryRow(ctx, `
		SELECT archived_at IS NOT NULL FROM submission WHERE id = $1 AND organization_id = $2 FOR NO KEY UPDATE
	`, id, orgID).Scan(&archived)
	if err != nil {
		return false, fmt.Errorf("queries: lock submission: %w", err)
	}
	return archived, nil
}

// UpdateSubmissionState stores state in preferences and archives when terminal
func (r *SubmissionRepository) UpdateSubmissionState(ctx context.Context, orgID, id string, state submission.SubmissionState) error {
	err := changeOne(ctx, r.db, `
		UPDATE submission
		SET
			preferences = preferences || jsonb_build_object('state', $3::text),
			archived_at = CASE
				WHEN $3::text = 'expired' THEN NOW()
				ELSE archived_at
			END,
			updated_at = NOW()
		WHERE id = $1 AND organization_id = $2
	`, id, orgID, string(state))
	if err != nil {
		return fmt.Errorf("queries: update submission state: %w", err)
	}

	return nil
}
