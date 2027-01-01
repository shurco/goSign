package queries

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/shurco/firmisto/internal/models"
)

// BrandQueries handles the branding of organizations
type BrandQueries struct {
	pool *pgxpool.Pool
}

// NewBrandQueries creates a new BrandQueries instance
func NewBrandQueries(pool *pgxpool.Pool) *BrandQueries {
	return &BrandQueries{pool: pool}
}

// StoredBrand is the brand of an organization as it is stored, with the name of the organization.
type StoredBrand struct {
	models.BrandSettings
	LogoFileID       string
	OrganizationName string
}

// GetBrand returns the brand of the organization, pgx.ErrNoRows if there is no such organization.
func (q *BrandQueries) GetBrand(ctx context.Context, orgID string) (StoredBrand, error) {
	var b StoredBrand
	err := q.pool.QueryRow(ctx, `
		SELECT o.name, COALESCE(b.name, ''), COALESCE(b.logo_file_id::text, ''), COALESCE(b.color, ''),
			COALESCE(b.sender_name, ''), COALESCE(b.reply_to, ''), COALESCE(b.email_footer, '')
		FROM organization o LEFT JOIN brand b ON b.organization_id = o.id
		WHERE o.id = $1
	`, orgID).Scan(&b.OrganizationName, &b.Name, &b.LogoFileID, &b.Color, &b.SenderName, &b.ReplyTo, &b.EmailFooter)
	if err != nil {
		return StoredBrand{}, fmt.Errorf("failed to get brand: %w", err)
	}
	return b, nil
}

// SaveBrand replaces the settings of the brand of the organization. The logo stays, see SwapLogo.
func (q *BrandQueries) SaveBrand(ctx context.Context, orgID string, s models.BrandSettings) error {
	_, err := q.pool.Exec(ctx, `
		INSERT INTO brand (organization_id, name, color, sender_name, reply_to, email_footer)
		VALUES ($1, $2, $3, $4, $5, $6)
		ON CONFLICT (organization_id) DO UPDATE SET name = EXCLUDED.name, color = EXCLUDED.color,
			sender_name = EXCLUDED.sender_name, reply_to = EXCLUDED.reply_to, email_footer = EXCLUDED.email_footer
	`, orgID, s.Name, s.Color, s.SenderName, s.ReplyTo, s.EmailFooter)
	if err != nil {
		return fmt.Errorf("failed to save brand: %w", err)
	}
	return nil
}

// SwapLogo makes the file, which is one of the organization, the logo of its brand and returns the one
// that was it before. An empty fileID takes the logo away.
func (q *BrandQueries) SwapLogo(ctx context.Context, orgID, fileID string) (old string, err error) {
	err = pgx.BeginFunc(ctx, q.pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `INSERT INTO brand (organization_id) VALUES ($1) ON CONFLICT (organization_id) DO NOTHING`, orgID); err != nil {
			return err
		}
		// The lock makes a second upload wait, so that no file is left without an owner.
		err := tx.QueryRow(ctx, `SELECT COALESCE(logo_file_id::text, '') FROM brand WHERE organization_id = $1 FOR UPDATE`, orgID).Scan(&old)
		if err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `UPDATE brand SET logo_file_id = NULLIF($2, '')::uuid WHERE organization_id = $1`, orgID, fileID)
		return err
	})
	if err != nil {
		return "", fmt.Errorf("failed to save the logo: %w", err)
	}
	return old, nil
}

// LogoAwaited tells whether a completed document of the organization still needs the file for its
// page of signatures: the document.completed of its journal names it, and its finished file is not there.
func (q *BrandQueries) LogoAwaited(ctx context.Context, orgID, fileID string) (awaited bool, err error) {
	err = q.pool.QueryRow(ctx, `
		SELECT EXISTS (
			SELECT 1 FROM document d JOIN document_event e ON e.document_id = d.id AND e.type = 'document.completed'
			WHERE d.organization_id = $1 AND d.status = 'completed' AND d.file_id IS NULL
				AND e.body -> 'data' -> 'brand' ->> 'logo_file_id' = $2
		)
	`, orgID, fileID).Scan(&awaited)
	if err != nil {
		return false, fmt.Errorf("failed to look for the documents of the logo: %w", err)
	}
	return awaited, nil
}
