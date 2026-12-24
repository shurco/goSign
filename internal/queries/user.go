package queries

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/shurco/gosign/internal/models"
)

// UserQueries handles user-related database operations
type UserQueries struct {
	pool *pgxpool.Pool
}

// NewUserQueries creates a new UserQueries instance
func NewUserQueries(pool *pgxpool.Pool) *UserQueries {
	return &UserQueries{pool: pool}
}

// UserRecord represents a user record from database
type UserRecord struct {
	ID              string
	FirstName       string
	LastName        string
	Email           string
	Password        string
	AccountID       string // the organization the user opens after signing in
	Role            int
	EmailVerified   bool
	EmailVerifiedAt *time.Time
	OTPSecret       string
	OTPEnabled      bool
	CreatedAt       time.Time
	UpdatedAt       time.Time
}

// homeOrganizationSQL gives the organization that "user" u opens after signing in: the last
// one while u is a member of it, else the personal one.
const homeOrganizationSQL = `COALESCE(
	(SELECT m.organization_id FROM organization_member m WHERE m.organization_id = u.last_organization_id AND m.user_id = u.id),
	(SELECT o.id FROM organization o WHERE o.personal_user_id = u.id))`

const hasUsersSQL = `SELECT EXISTS (SELECT 1 FROM "user")`

// HasUsers reports whether any user is registered, archived ones included.
func (q *UserQueries) HasUsers(ctx context.Context) (bool, error) {
	var exists bool
	if err := q.pool.QueryRow(ctx, hasUsersSQL).Scan(&exists); err != nil {
		return false, fmt.Errorf("failed to check for users: %w", err)
	}
	return exists, nil
}

// CreateUser creates a new user who owns a personal organization.
// The first user becomes the server admin with a verified email.
func (q *UserQueries) CreateUser(ctx context.Context, email, password, firstName, lastName string) (*UserRecord, error) {
	// The first-user check below needs a fresh snapshot after the lock.
	tx, err := q.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.ReadCommitted})
	if err != nil {
		return nil, fmt.Errorf("failed to begin transaction: %w", err)
	}
	defer tx.Rollback(ctx)

	// Serialize sign-ups until commit so only one of them can see an empty table.
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtext('gosign_first_user'))`); err != nil {
		return nil, fmt.Errorf("failed to lock user creation: %w", err)
	}
	var hasUsers bool
	if err := tx.QueryRow(ctx, hasUsersSQL).Scan(&hasUsers); err != nil {
		return nil, fmt.Errorf("failed to check for users: %w", err)
	}
	role, verified := models.UserRoleUser, false
	if !hasUsers {
		role, verified = models.UserRoleAdmin, true
	}

	userID := uuid.New().String()
	var verifiedAt *time.Time
	err = tx.QueryRow(ctx, `
		INSERT INTO "user" (id, first_name, last_name, email, password, role, email_verified, email_verified_at, otp_enabled, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, CASE WHEN $7 THEN NOW() END, $8, NOW(), NOW())
		RETURNING email_verified_at
	`, userID, firstName, lastName, email, password, role, verified, false).Scan(&verifiedAt)
	if err != nil {
		return nil, fmt.Errorf("failed to create user: %w", err)
	}

	var organizationID string
	err = tx.QueryRow(ctx, `
		WITH personal AS (
			INSERT INTO organization (name, personal_user_id)
			VALUES (left(COALESCE(NULLIF(btrim(concat_ws(' ', $2::text, $3::text)), ''), $4::text), 255), $1)
			RETURNING id
		)
		INSERT INTO organization_member (organization_id, user_id, role)
		SELECT id, $1, 'owner' FROM personal
		RETURNING organization_id
	`, userID, firstName, lastName, email).Scan(&organizationID)
	if err != nil {
		return nil, fmt.Errorf("failed to create personal organization: %w", err)
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, fmt.Errorf("failed to commit transaction: %w", err)
	}

	return &UserRecord{
		ID:              userID,
		FirstName:       firstName,
		LastName:        lastName,
		Email:           email,
		Password:        password,
		AccountID:       organizationID,
		Role:            int(role),
		EmailVerified:   verified,
		EmailVerifiedAt: verifiedAt,
		OTPEnabled:      false,
		CreatedAt:       time.Now(),
		UpdatedAt:       time.Now(),
	}, nil
}

// GetUserByEmail retrieves user by email
func (q *UserQueries) GetUserByEmail(ctx context.Context, email string) (*UserRecord, error) {
	var user UserRecord
	err := q.pool.QueryRow(ctx, `
		SELECT id, first_name, last_name, email, password, `+homeOrganizationSQL+`, role,
		       email_verified, email_verified_at, COALESCE((otp_secret->>'secret')::text, '') as otp_secret, 
		       otp_enabled, created_at, updated_at
		FROM "user" u
		WHERE email = $1 AND archived_at IS NULL
	`, email).Scan(
		&user.ID, &user.FirstName, &user.LastName, &user.Email, &user.Password,
		&user.AccountID, &user.Role, &user.EmailVerified, &user.EmailVerifiedAt,
		&user.OTPSecret, &user.OTPEnabled, &user.CreatedAt, &user.UpdatedAt,
	)
	if err != nil {
		return nil, fmt.Errorf("failed to get user by email: %w", err)
	}
	return &user, nil
}

// GetUserByID retrieves user by ID
func (q *UserQueries) GetUserByID(ctx context.Context, userID string) (*UserRecord, error) {
	var user UserRecord
	err := q.pool.QueryRow(ctx, `
		SELECT id, first_name, last_name, email, password, `+homeOrganizationSQL+`, role,
		       email_verified, email_verified_at, COALESCE((otp_secret->>'secret')::text, '') as otp_secret,
		       otp_enabled, created_at, updated_at
		FROM "user" u
		WHERE id = $1 AND archived_at IS NULL
	`, userID).Scan(
		&user.ID, &user.FirstName, &user.LastName, &user.Email, &user.Password,
		&user.AccountID, &user.Role, &user.EmailVerified, &user.EmailVerifiedAt,
		&user.OTPSecret, &user.OTPEnabled, &user.CreatedAt, &user.UpdatedAt,
	)
	if err != nil {
		return nil, fmt.Errorf("failed to get user by ID: %w", err)
	}
	return &user, nil
}

// UpdatePassword updates user password
func (q *UserQueries) UpdatePassword(ctx context.Context, userID, hashedPassword string) error {
	_, err := q.pool.Exec(ctx, `
		UPDATE "user"
		SET password = $1, updated_at = NOW()
		WHERE id = $2
	`, hashedPassword, userID)
	if err != nil {
		return fmt.Errorf("failed to update password: %w", err)
	}
	return nil
}

// MarkEmailAsVerified marks user email as verified
func (q *UserQueries) MarkEmailAsVerified(ctx context.Context, userID string) error {
	_, err := q.pool.Exec(ctx, `
		UPDATE "user"
		SET email_verified = true, email_verified_at = NOW(), updated_at = NOW()
		WHERE id = $1
	`, userID)
	if err != nil {
		return fmt.Errorf("failed to mark email as verified: %w", err)
	}
	return nil
}

// PromoteToAdmin gives the user the admin role and marks the email as verified.
// The address is compared as at sign-in; returns pgx.ErrNoRows if there is no such user.
func (q *UserQueries) PromoteToAdmin(ctx context.Context, email string) error {
	tag, err := q.pool.Exec(ctx, `
		UPDATE "user"
		SET role = $2, email_verified = true, email_verified_at = COALESCE(email_verified_at, NOW()), updated_at = NOW()
		WHERE email = $1 AND archived_at IS NULL
	`, email, models.UserRoleAdmin)
	if err != nil {
		return fmt.Errorf("failed to promote user: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return pgx.ErrNoRows
	}
	return nil
}

// CreatePasswordResetToken creates a password reset token
func (q *UserQueries) CreatePasswordResetToken(ctx context.Context, userID string, expiresIn time.Duration) (string, error) {
	token, err := generateSecureToken(32)
	if err != nil {
		return "", fmt.Errorf("failed to generate token: %w", err)
	}

	expiresAt := time.Now().UTC().Add(expiresIn) // the column has no time zone
	_, err = q.pool.Exec(ctx, `
		INSERT INTO password_reset_token (user_id, token, expires_at, created_at)
		VALUES ($1, $2, $3, NOW())
	`, userID, token, expiresAt)
	if err != nil {
		return "", fmt.Errorf("failed to create password reset token: %w", err)
	}

	return token, nil
}

// ValidatePasswordResetToken validates and returns userID for a password reset token
func (q *UserQueries) ValidatePasswordResetToken(ctx context.Context, token string) (string, error) {
	var userID string
	var expiresAt time.Time
	var usedAt *time.Time

	err := q.pool.QueryRow(ctx, `
		SELECT user_id, expires_at, used_at
		FROM password_reset_token
		WHERE token = $1
	`, token).Scan(&userID, &expiresAt, &usedAt)
	if err != nil {
		return "", fmt.Errorf("invalid or expired token: %w", err)
	}

	if usedAt != nil {
		return "", fmt.Errorf("token already used")
	}

	if time.Now().After(expiresAt) {
		return "", fmt.Errorf("token expired")
	}

	return userID, nil
}

// MarkPasswordResetTokenAsUsed marks token as used
func (q *UserQueries) MarkPasswordResetTokenAsUsed(ctx context.Context, token string) error {
	_, err := q.pool.Exec(ctx, `
		UPDATE password_reset_token
		SET used_at = NOW()
		WHERE token = $1
	`, token)
	if err != nil {
		return fmt.Errorf("failed to mark token as used: %w", err)
	}
	return nil
}

// MarkUserPasswordResetTokensAsUsed marks all unused tokens of the user as used
func (q *UserQueries) MarkUserPasswordResetTokensAsUsed(ctx context.Context, userID string) error {
	_, err := q.pool.Exec(ctx, `
		UPDATE password_reset_token
		SET used_at = NOW()
		WHERE user_id = $1 AND used_at IS NULL
	`, userID)
	if err != nil {
		return fmt.Errorf("failed to mark tokens as used: %w", err)
	}
	return nil
}

// HasRecentPasswordResetToken reports whether the user got an unused token within the given time
func (q *UserQueries) HasRecentPasswordResetToken(ctx context.Context, userID string, within time.Duration) (bool, error) {
	return q.hasRecentToken(ctx, "password_reset_token", userID, within)
}

// CreateEmailVerificationToken creates an email verification token
func (q *UserQueries) CreateEmailVerificationToken(ctx context.Context, userID string, expiresIn time.Duration) (string, error) {
	token, err := generateSecureToken(32)
	if err != nil {
		return "", fmt.Errorf("failed to generate token: %w", err)
	}

	expiresAt := time.Now().UTC().Add(expiresIn) // the column has no time zone
	_, err = q.pool.Exec(ctx, `
		INSERT INTO email_verification_token (user_id, token, expires_at, created_at)
		VALUES ($1, $2, $3, NOW())
	`, userID, token, expiresAt)
	if err != nil {
		return "", fmt.Errorf("failed to create email verification token: %w", err)
	}

	return token, nil
}

// HasRecentEmailVerificationToken reports whether the user got an unused token within the given time
func (q *UserQueries) HasRecentEmailVerificationToken(ctx context.Context, userID string, within time.Duration) (bool, error) {
	return q.hasRecentToken(ctx, "email_verification_token", userID, within)
}

// hasRecentToken puts table into the query as is, so it must be a constant.
func (q *UserQueries) hasRecentToken(ctx context.Context, table, userID string, within time.Duration) (bool, error) {
	var exists bool
	err := q.pool.QueryRow(ctx, `
		SELECT EXISTS (
			SELECT 1
			FROM `+table+`
			WHERE user_id = $1 AND used_at IS NULL AND created_at > NOW() - $2::interval
		)
	`, userID, within).Scan(&exists)
	if err != nil {
		return false, fmt.Errorf("failed to check %s: %w", table, err)
	}
	return exists, nil
}

// ValidateEmailVerificationToken validates and returns userID for an email verification token
func (q *UserQueries) ValidateEmailVerificationToken(ctx context.Context, token string) (string, error) {
	var userID string
	var expiresAt time.Time
	var usedAt *time.Time

	err := q.pool.QueryRow(ctx, `
		SELECT user_id, expires_at, used_at
		FROM email_verification_token
		WHERE token = $1
	`, token).Scan(&userID, &expiresAt, &usedAt)
	if err != nil {
		return "", fmt.Errorf("invalid or expired token: %w", err)
	}

	if usedAt != nil {
		return "", fmt.Errorf("token already used")
	}

	if time.Now().After(expiresAt) {
		return "", fmt.Errorf("token expired")
	}

	return userID, nil
}

// MarkEmailVerificationTokenAsUsed marks token as used
func (q *UserQueries) MarkEmailVerificationTokenAsUsed(ctx context.Context, token string) error {
	_, err := q.pool.Exec(ctx, `
		UPDATE email_verification_token
		SET used_at = NOW()
		WHERE token = $1
	`, token)
	if err != nil {
		return fmt.Errorf("failed to mark token as used: %w", err)
	}
	return nil
}

// Enable2FA enables 2FA for user
func (q *UserQueries) Enable2FA(ctx context.Context, userID, secret string) error {
	_, err := q.pool.Exec(ctx, `
		UPDATE "user"
		SET otp_secret = jsonb_build_object('secret', $1), 
		    otp_enabled = true, 
		    updated_at = NOW()
		WHERE id = $2
	`, secret, userID)
	if err != nil {
		return fmt.Errorf("failed to enable 2FA: %w", err)
	}
	return nil
}

// UpdateUserLocale updates user's preferred locale
func (q *UserQueries) UpdateUserLocale(ctx context.Context, userID, locale string) error {
	_, err := q.pool.Exec(ctx, `
		UPDATE "user"
		SET preferred_locale = $1, updated_at = NOW()
		WHERE id = $2
	`, locale, userID)
	if err != nil {
		return fmt.Errorf("failed to update user locale: %w", err)
	}
	return nil
}

// GetUserHomeOrganizationID returns the organization the user opens after signing in.
func (q *UserQueries) GetUserHomeOrganizationID(ctx context.Context, userID string) (string, error) {
	var organizationID string
	err := q.pool.QueryRow(ctx, `SELECT `+homeOrganizationSQL+` FROM "user" u WHERE u.id = $1`, userID).Scan(&organizationID)
	if err != nil {
		return "", fmt.Errorf("failed to get user organization: %w", err)
	}
	return organizationID, nil
}

// Disable2FA disables 2FA for user
func (q *UserQueries) Disable2FA(ctx context.Context, userID string) error {
	_, err := q.pool.Exec(ctx, `
		UPDATE "user"
		SET otp_secret = '{}'::jsonb,
		    otp_enabled = false, 
		    consumed_timestep = NULL,
		    updated_at = NOW()
		WHERE id = $1
	`, userID)
	if err != nil {
		return fmt.Errorf("failed to disable 2FA: %w", err)
	}
	return nil
}

// UpdateLoginInfo updates user login information
func (q *UserQueries) UpdateLoginInfo(ctx context.Context, userID, ipAddress string) error {
	_, err := q.pool.Exec(ctx, `
		UPDATE "user"
		SET last_sign_in_at = current_sign_in_at,
		    last_sign_in_ip = current_sign_in_ip,
		    current_sign_in_at = NOW(),
		    current_sign_in_ip = $2::inet,
		    sign_in_count = NOT sign_in_count,
		    updated_at = NOW()
		WHERE id = $1
	`, userID, ipAddress)
	if err != nil {
		return fmt.Errorf("failed to update login info: %w", err)
	}
	return nil
}

// CreateOrUpdateOAuthAccount creates or updates OAuth account link
func (q *UserQueries) CreateOrUpdateOAuthAccount(ctx context.Context, userID, provider, providerUserID, accessToken, refreshToken string, expiresAt *time.Time) error {
	_, err := q.pool.Exec(ctx, `
		INSERT INTO oauth_account (user_id, provider, provider_user_id, access_token, refresh_token, expires_at, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6, NOW(), NOW())
		ON CONFLICT (provider, provider_user_id)
		DO UPDATE SET
			access_token = EXCLUDED.access_token,
			refresh_token = EXCLUDED.refresh_token,
			expires_at = EXCLUDED.expires_at,
			updated_at = NOW()
	`, userID, provider, providerUserID, accessToken, refreshToken, expiresAt)
	if err != nil {
		return fmt.Errorf("failed to create/update OAuth account: %w", err)
	}
	return nil
}

// GetUserByOAuthProvider retrieves user by OAuth provider and provider user ID
func (q *UserQueries) GetUserByOAuthProvider(ctx context.Context, provider, providerUserID string) (*UserRecord, error) {
	var user UserRecord
	err := q.pool.QueryRow(ctx, `
		SELECT u.id, u.first_name, u.last_name, u.email, u.password, `+homeOrganizationSQL+`, u.role,
		       u.email_verified, u.email_verified_at, COALESCE((u.otp_secret->>'secret')::text, '') as otp_secret,
		       u.otp_enabled, u.created_at, u.updated_at
		FROM "user" u
		JOIN oauth_account oa ON oa.user_id = u.id
		WHERE oa.provider = $1 AND oa.provider_user_id = $2 AND u.archived_at IS NULL
	`, provider, providerUserID).Scan(
		&user.ID, &user.FirstName, &user.LastName, &user.Email, &user.Password,
		&user.AccountID, &user.Role, &user.EmailVerified, &user.EmailVerifiedAt,
		&user.OTPSecret, &user.OTPEnabled, &user.CreatedAt, &user.UpdatedAt,
	)
	if err != nil {
		return nil, fmt.Errorf("failed to get user by OAuth provider: %w", err)
	}
	return &user, nil
}

// generateSecureToken generates a cryptographically secure random token
func generateSecureToken(length int) (string, error) {
	bytes := make([]byte, length)
	if _, err := rand.Read(bytes); err != nil {
		return "", err
	}
	return hex.EncodeToString(bytes), nil
}
