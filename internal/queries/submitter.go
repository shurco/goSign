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

	err = changeOne(ctx, r.db, `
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
	rows, err := r.db.Query(ctx, submitterSelectSQL+ofOrganizationSQL+`
		WHERE s.submission_id = $2
		ORDER BY (s.metadata->>'order')::int NULLS LAST, s.created_at
	`, orgID, submissionID)
	if err != nil {
		return nil, fmt.Errorf("queries: get submitters: %w", err)
	}
	defer rows.Close()

	return collectSubmitters(rows, "get submitters")
}

// GetSubmitter returns a submitter by id
func (r *SubmissionRepository) GetSubmitter(ctx context.Context, orgID, id string) (*models.Submitter, error) {
	row := r.db.QueryRow(ctx, submitterSelectSQL+ofOrganizationSQL+` WHERE s.id = $2`, orgID, id)
	submitter, err := scanSubmitterRow(row)
	if err != nil {
		return nil, fmt.Errorf("queries: get submitter: %w", err)
	}
	return submitter, nil
}

// GetSubmitterBySlug returns a submitter by signing slug
func (r *SubmissionRepository) GetSubmitterBySlug(ctx context.Context, slug string) (*models.Submitter, error) {
	row := r.db.QueryRow(ctx, submitterSelectSQL+` WHERE s.slug = $1`, slug)
	submitter, err := scanSubmitterRow(row)
	if err != nil {
		return nil, fmt.Errorf("queries: get submitter by slug: %w", err)
	}
	return submitter, nil
}

// UnfinishedSignerSQL is true while the signer s may sign or decline: the signer has done neither,
// nobody else has declined, and the document is not archived, which means expired or cancelled. It
// belongs into the UPDATE itself, so that of a complete and a decline at the same moment only one
// wins.
const UnfinishedSignerSQL = `s.status NOT IN ('completed', 'declined')
	AND EXISTS (SELECT 1 FROM submission d WHERE d.id = s.submission_id AND d.archived_at IS NULL)
	AND NOT EXISTS (SELECT 1 FROM submitter o WHERE o.submission_id = s.submission_id AND o.status = 'declined')`

// SignerMessage is what a message to a signer needs.
type SignerMessage struct {
	Email, Phone, Name string
	Slug               string // of the signing link
	DocumentName       string
	Locale             string // of the document, can be empty
	Open               bool   // the signer can still sign, and the organization is not archived
}

// GetSignerMessage returns the current state of a signer, also in an archived organization.
func (r *SubmissionRepository) GetSignerMessage(ctx context.Context, orgID, submitterID string) (*SignerMessage, error) {
	var m SignerMessage
	err := r.db.QueryRow(ctx, `
		SELECT COALESCE(s.email, ''), COALESCE(s.phone, ''), COALESCE(s.name, ''), s.slug,
		       COALESCE(t.name, ''), COALESCE(doc.locale, ''), org.archived_at IS NULL AND `+UnfinishedSignerSQL+`
		FROM submitter s
		JOIN submission doc ON doc.id = s.submission_id AND doc.organization_id = $1
		JOIN organization org ON org.id = doc.organization_id
		LEFT JOIN template t ON t.id = doc.template_id
		WHERE s.id = $2
	`, orgID, submitterID).Scan(&m.Email, &m.Phone, &m.Name, &m.Slug, &m.DocumentName, &m.Locale, &m.Open)
	if err != nil {
		return nil, fmt.Errorf("queries: get signer message: %w", err)
	}
	return &m, nil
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
