package queries

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/shurco/firmisto/internal/models"
)

// SessionQueries reads and writes the sessions. The database keeps only the hash of a refresh token.
type SessionQueries struct {
	*pgxpool.Pool
}

// liveSession is the SQL condition for a session s of user u that works.
const liveSession = `u.id = s.user_id AND u.archived_at IS NULL AND s.revoked_at IS NULL AND s.expires_at > now()`

// NewSession is a sign-in that has just succeeded.
type NewSession struct {
	ID string
	// User is the row as it was read when the user proved who they are.
	User         *UserRecord
	Method       string // "password" or "oidc"
	RefreshToken string
	UserAgent    string
	IP           string
	TTL          time.Duration
}

// CreateSession stores the session, keeps when and from where the user has signed in, and returns the
// organization the session opens: the last one of the user while they are in it, else the personal one.
//
// The error wraps pgx.ErrNoRows if the user is archived, or if the password or 2FA has changed since
// n.User was read: the proof is too old. It is one statement, which locks the user, so it cannot
// come between a change of the password and the end of the sessions.
func (q *SessionQueries) CreateSession(ctx context.Context, n NewSession) (orgID string, err error) {
	err = q.QueryRow(ctx, `
		WITH signed_in AS (
			UPDATE "user" u
			SET last_sign_in_at = current_sign_in_at, last_sign_in_ip = current_sign_in_ip,
			    current_sign_in_at = now(), current_sign_in_ip = NULLIF($5, '')::inet,
			    sign_in_count = NOT sign_in_count, updated_at = now()
			WHERE u.id = $2 AND COALESCE(u.password, '') = $3 AND u.otp_enabled = $4 AND u.archived_at IS NULL
			RETURNING u.id, `+organizationSQL(`u.last_organization_id`)+` AS organization_id
		)
		INSERT INTO session (id, user_id, organization_id, refresh_hash, user_agent, ip, method, expires_at)
		SELECT $1, id, organization_id, $6, $7, NULLIF($5, '')::inet, $8, now() + $9::interval FROM signed_in
		RETURNING organization_id
	`, n.ID, n.User.ID, n.User.Password, n.User.OTPEnabled, n.IP, hashToken(n.RefreshToken), n.UserAgent, n.Method, n.TTL).Scan(&orgID)
	if err != nil {
		return "", fmt.Errorf("failed to create session: %w", err)
	}
	return orgID, nil
}

// Renewal replaces the refresh token of a session.
type Renewal struct {
	SessionID string
	Old, New  string // the refresh tokens
	UserAgent string
	IP        string
	Idle      time.Duration // the session ends this long after the last renewal
	Longest   time.Duration // and at most this long after the sign-in
}

// RenewedSession is a session with its new refresh token.
type RenewedSession struct {
	UserID         string
	OrganizationID string
	ExpiresAt      time.Time
}

// RotateSession stores the new refresh token. The session stays in its organization while the user is
// in it, else it goes to the personal one. It gives pgx.ErrNoRows if the session has ended or the old
// token is not the current one: of parallel requests with one token only one renews it.
func (q *SessionQueries) RotateSession(ctx context.Context, r Renewal) (RenewedSession, error) {
	var s RenewedSession
	err := q.QueryRow(ctx, `
		UPDATE session s
		SET previous_hash = s.refresh_hash, refresh_hash = $3, last_seen_at = now(),
		    expires_at = LEAST(now() + $4::interval, s.created_at + $5::interval),
		    user_agent = $6, ip = NULLIF($7, '')::inet,
		    organization_id = `+organizationSQL(`s.organization_id`)+`
		FROM "user" u
		WHERE s.id = $1 AND s.refresh_hash = $2 AND `+liveSession+`
		RETURNING s.user_id, s.organization_id, s.expires_at
	`, r.SessionID, hashToken(r.Old), hashToken(r.New), r.Idle, r.Longest, r.UserAgent, r.IP).Scan(&s.UserID, &s.OrganizationID, &s.ExpiresAt)
	if err != nil {
		return RenewedSession{}, fmt.Errorf("failed to rotate session: %w", err)
	}
	return s, nil
}

// UsedSession is a live session to which a refresh token was sent that is not the current one.
type UsedSession struct {
	UserID         string
	OrganizationID string
	// JustReplaced: the token is the one before the current one, and no older than the grace.
	JustReplaced bool
}

// SessionOfUsedToken tells what an old refresh token of a live session means. It gives pgx.ErrNoRows
// if the session has ended.
func (q *SessionQueries) SessionOfUsedToken(ctx context.Context, sessionID, token string, grace time.Duration) (UsedSession, error) {
	var s UsedSession
	err := q.QueryRow(ctx, `
		SELECT s.user_id, `+organizationSQL(`s.organization_id`)+`,
		       s.previous_hash IS NOT DISTINCT FROM $2 AND s.last_seen_at > now() - $3::interval
		FROM session s JOIN "user" u ON `+liveSession+`
		WHERE s.id = $1
	`, sessionID, hashToken(token), grace).Scan(&s.UserID, &s.OrganizationID, &s.JustReplaced)
	if err != nil {
		return UsedSession{}, fmt.Errorf("failed to read session: %w", err)
	}
	return s, nil
}

// SwitchSession moves a live session of the user to the organization, or to the personal one if the
// user is not in it, and returns where it is now. It gives pgx.ErrNoRows if the session has ended.
func (q *SessionQueries) SwitchSession(ctx context.Context, orgID, userID, sessionID string) (string, error) {
	var opened string
	err := q.QueryRow(ctx, `
		UPDATE session s SET organization_id = `+organizationSQL(`$1`)+`
		FROM "user" u
		WHERE s.id = $3 AND s.user_id = $2 AND `+liveSession+`
		RETURNING s.organization_id
	`, orgID, userID, sessionID).Scan(&opened)
	if err != nil {
		return "", fmt.Errorf("failed to switch session: %w", err)
	}
	return opened, nil
}

// RevokeSession ends one session of the user. It gives pgx.ErrNoRows if the user has no such session.
func (q *SessionQueries) RevokeSession(ctx context.Context, userID, sessionID string) error {
	return changeOne(ctx, q, `UPDATE session SET revoked_at = now() WHERE id = $2 AND user_id = $1 AND revoked_at IS NULL`, userID, sessionID)
}

// RevokeSessions ends the sessions of the user except keep; an empty keep ends all of them. To go with
// a change of the credentials, run it after the change in the same transaction, see endSessions.
func RevokeSessions(ctx context.Context, q Querier, userID, keep string) error {
	_, err := q.Exec(ctx, `UPDATE session SET revoked_at = now() WHERE user_id = $1 AND revoked_at IS NULL AND id::text <> $2`, userID, keep)
	if err != nil {
		return fmt.Errorf("failed to revoke sessions: %w", err)
	}
	return nil
}

// ListSessions returns the sessions of the user that work.
func (q *SessionQueries) ListSessions(ctx context.Context, userID string) ([]models.Session, error) {
	rows, err := q.Query(ctx, `
		SELECT id, user_agent, COALESCE(host(ip), ''), method, created_at, last_seen_at, expires_at
		FROM session
		WHERE user_id = $1 AND revoked_at IS NULL AND expires_at > now()
	`, userID)
	if err != nil {
		return nil, fmt.Errorf("failed to list sessions: %w", err)
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (models.Session, error) {
		var s models.Session
		err := row.Scan(&s.ID, &s.UserAgent, &s.IP, &s.Method, &s.CreatedAt, &s.LastSeenAt, &s.ExpiresAt)
		return s, err
	})
}

// DeleteEndedSessions deletes the sessions that are revoked or expired, of all users.
func (q *SessionQueries) DeleteEndedSessions(ctx context.Context) error {
	_, err := q.Exec(ctx, `DELETE FROM session WHERE revoked_at IS NOT NULL OR expires_at <= now()`)
	return err
}
