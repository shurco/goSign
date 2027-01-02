package queries

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/shurco/firmisto/internal/secrets"
)

// idempotencyKeyLife is how long a key remembers its request.
const idempotencyKeyLife = 24 * time.Hour

// IdempotentRequest is what is known about the first request with a key.
type IdempotentRequest struct {
	RequestHash []byte
	ResourceID  string
	Done        bool
	Status      int    // of the answer, if Done
	Response    []byte // body of the answer, if Done
	// LockedUntil is set by a claim. It tells the attempt that has claimed from one that takes over later.
	LockedUntil time.Time
}

// IdempotencyQueries keep the keys of the requests that create something.
type IdempotencyQueries struct{ q Querier }

// NewIdempotencyQueries creates the queries.
func NewIdempotencyQueries(q Querier) *IdempotencyQueries { return &IdempotencyQueries{q: q} }

// Claim gives the key of the organization to a request, for as long as lease. The key is free if it is
// new, older than a day, or left by a request with the same hash whose lease has run out: then that
// request has died, and its resource id stays. If the key is not free, claimed is false and the result
// is about the request that has it.
func (q *IdempotencyQueries) Claim(ctx context.Context, orgID, key string, hash []byte, resourceID string, lease time.Duration) (r IdempotentRequest, claimed bool, err error) {
	r.RequestHash = hash
	err = q.q.QueryRow(ctx, `
		INSERT INTO idempotency_key AS k (organization_id, key, request_hash, resource_id, locked_until)
		VALUES ($1, $2, $3, $4, now() + $5::interval)
		ON CONFLICT (organization_id, key) DO UPDATE SET
			request_hash = excluded.request_hash,
			resource_id = CASE WHEN k.created_at > now() - $6::interval THEN k.resource_id ELSE excluded.resource_id END,
			created_at = CASE WHEN k.created_at > now() - $6::interval THEN k.created_at ELSE excluded.created_at END,
			state = 'running', status_code = NULL, response_enc = NULL, locked_until = excluded.locked_until
		WHERE k.created_at <= now() - $6::interval
			OR (k.state = 'running' AND k.locked_until <= now() AND k.request_hash = excluded.request_hash)
		RETURNING resource_id, locked_until
	`, orgID, key, hash, resourceID, lease, idempotencyKeyLife).Scan(&r.ResourceID, &r.LockedUntil)
	if !errors.Is(err, pgx.ErrNoRows) {
		return r, err == nil, err
	}

	var response string
	err = q.q.QueryRow(ctx, `
		SELECT request_hash, resource_id, state = 'done', coalesce(status_code, 0), coalesce(response_enc, '')
		FROM idempotency_key WHERE organization_id = $1 AND key = $2
	`, orgID, key).Scan(&r.RequestHash, &r.ResourceID, &r.Done, &r.Status, &response)
	if errors.Is(err, pgx.ErrNoRows) { // deleted just now: the same answer as for a running request
		return r, false, nil
	}
	if err != nil || !r.Done {
		return r, false, err
	}
	r.Response, err = secrets.Decrypt(response)
	return r, false, err
}

// Save stores the answer of the attempt that has claimed the key until lockedUntil. An attempt whose
// lease another one has taken over stores nothing.
func (q *IdempotencyQueries) Save(ctx context.Context, orgID, key string, lockedUntil time.Time, status int, response []byte) error {
	sealed, err := secrets.Encrypt(response)
	if err != nil {
		return err
	}
	_, err = q.q.Exec(ctx, `
		UPDATE idempotency_key SET state = 'done', status_code = $4, response_enc = $5
		WHERE organization_id = $1 AND key = $2 AND locked_until = $3 AND state = 'running'
	`, orgID, key, lockedUntil, status, sealed)
	return err
}

// Release ends the lease of an attempt that has no answer to keep. The next one runs at once, with
// the same resource id. An attempt whose lease another one has taken over ends nothing.
func (q *IdempotencyQueries) Release(ctx context.Context, orgID, key string, lockedUntil time.Time) error {
	_, err := q.q.Exec(ctx, `
		UPDATE idempotency_key SET locked_until = now()
		WHERE organization_id = $1 AND key = $2 AND locked_until = $3 AND state = 'running'
	`, orgID, key, lockedUntil)
	return err
}

// Purge forgets the keys of every organization that are older than their life, with their answers.
func (q *IdempotencyQueries) Purge(ctx context.Context) error {
	_, err := q.q.Exec(ctx, `DELETE FROM idempotency_key WHERE created_at <= now() - $1::interval`, idempotencyKeyLife)
	return err
}
