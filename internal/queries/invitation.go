package queries

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"time"

	"github.com/google/uuid"

	"github.com/shurco/gosign/internal/models"
)

// hashInvitationToken returns what the database keeps of an invitation token
func hashInvitationToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

// CreateOrganizationInvitation creates a new invitation
func (q *OrganizationQueries) CreateOrganizationInvitation(ctx context.Context, invitation *models.OrganizationInvitation) error {
	query := `
		INSERT INTO "organization_invitation" (
			"id", "organization_id", "email", "role", "token_hash", "expires_at",
			"invited_by_id", "created_at", "accepted_at"
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
	`

	if invitation.CreatedAt.IsZero() {
		invitation.CreatedAt = time.Now()
	}

	_, err := q.Exec(ctx, query,
		invitation.ID,
		invitation.OrganizationID,
		invitation.Email,
		invitation.Role,
		hashInvitationToken(invitation.Token),
		invitation.ExpiresAt,
		invitation.InvitedByID,
		invitation.CreatedAt,
		invitation.AcceptedAt,
	)

	if err != nil {
		// Error returned to handler for logging with context
		return err

	}
	return nil
}

// GetOrganizationInvitation retrieves an invitation by token
func (q *OrganizationQueries) GetOrganizationInvitation(ctx context.Context, token string) (*models.OrganizationInvitation, error) {
	query := `
		SELECT id, organization_id, email, role, expires_at,
		       invited_by_id, created_at, accepted_at
		FROM "organization_invitation"
		WHERE token_hash = $1 AND expires_at > $2 AND accepted_at IS NULL
	`

	var invitation models.OrganizationInvitation
	err := q.QueryRow(ctx, query, hashInvitationToken(token), time.Now()).Scan(
		&invitation.ID,
		&invitation.OrganizationID,
		&invitation.Email,
		&invitation.Role,
		&invitation.ExpiresAt,
		&invitation.InvitedByID,
		&invitation.CreatedAt,
		&invitation.AcceptedAt,
	)

	if err != nil {
		if err.Error() == "no rows in result set" {
			return nil, nil // Invitation not found or expired
		}
		// Error returned to handler for logging with context
		return nil, err

	}

	return &invitation, nil
}

// AcceptOrganizationInvitation marks an invitation as accepted
func (q *OrganizationQueries) AcceptOrganizationInvitation(ctx context.Context, token string, userID string) error {
	// First get the invitation
	invitation, err := q.GetOrganizationInvitation(ctx, token)
	if err != nil {
		return err
	}
	if invitation == nil {
		return fmt.Errorf("invitation not found or expired")
	}

	// Mark invitation as accepted
	query := `
		UPDATE "organization_invitation"
		SET accepted_at = $2
		WHERE id = $1
	`

	_, err = q.Exec(ctx, query, invitation.ID, time.Now())
	if err != nil {
		// Error returned to handler for logging with context
		return err

	}

	// Add user as member
	member := &models.OrganizationMember{
		ID:             generateID(),
		OrganizationID: invitation.OrganizationID,
		UserID:         userID,
		Role:           invitation.Role,
	}

	return q.AddOrganizationMember(ctx, member)
}

// GetOrganizationInvitations retrieves all pending invitations for an organization
func (q *OrganizationQueries) GetOrganizationInvitations(ctx context.Context, orgID string) ([]models.OrganizationInvitation, error) {
	query := `
		SELECT id, organization_id, email, role, expires_at,
		       invited_by_id, created_at, accepted_at
		FROM "organization_invitation"
		WHERE organization_id = $1 AND accepted_at IS NULL AND expires_at > $2
		ORDER BY created_at DESC
	`

	rows, err := q.Query(ctx, query, orgID, time.Now())
	if err != nil {
		// Error returned to handler for logging with context
		return nil, err

	}
	defer rows.Close()

	var invitations []models.OrganizationInvitation
	for rows.Next() {
		var invitation models.OrganizationInvitation
		err := rows.Scan(
			&invitation.ID,
			&invitation.OrganizationID,
			&invitation.Email,
			&invitation.Role,
			&invitation.ExpiresAt,
			&invitation.InvitedByID,
			&invitation.CreatedAt,
			&invitation.AcceptedAt,
		)
		if err != nil {
			// Error returned to handler for logging with context
			return nil, err
		}
		invitations = append(invitations, invitation)
	}

	if err := rows.Err(); err != nil {
		// Error returned to handler for logging with context
		return nil, err

	}

	return invitations, nil
}

// DeleteOrganizationInvitation deletes an invitation
func (q *OrganizationQueries) DeleteOrganizationInvitation(ctx context.Context, orgID, email string) error {
	query := `
		DELETE FROM "organization_invitation"
		WHERE organization_id = $1 AND email = $2 AND accepted_at IS NULL
	`

	_, err := q.Exec(ctx, query, orgID, email)
	if err != nil {
		// Error returned to handler for logging with context
		return err

	}
	return nil
}

// Helper function to generate ID using UUID
func generateID() string {
	return uuid.New().String()
}
