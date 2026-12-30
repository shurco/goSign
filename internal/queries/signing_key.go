package queries

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"
)

// SigningKey is a row of the table signing_key.
type SigningKey struct {
	ID, Kind, Name string
	Cert           []byte   // DER
	Chain          [][]byte // DER, the issuer of Cert first
	PrivateKey     []byte   // PKCS#8. Only ActiveKey reads it
	Fingerprint    string
	NotBefore      time.Time
	NotAfter       time.Time
	Active         bool
	CreatedBy      string // only for AddActiveKey, empty if no person has made it
	CreatedAt      time.Time
}

// signingKeyColumns has no private key: it leaves the database only to sign.
const signingKeyColumns = `id, kind, name, cert_der, chain_der, fingerprint, not_before, not_after, active, created_at`

// scanSigningKey reads a row with signingKeyColumns and the columns after them.
func scanSigningKey(row pgx.Row, more ...any) (SigningKey, error) {
	var k SigningKey
	err := row.Scan(append([]any{
		&k.ID, &k.Kind, &k.Name, &k.Cert, &k.Chain, &k.Fingerprint, &k.NotBefore, &k.NotAfter, &k.Active, &k.CreatedAt,
	}, more...)...)
	return k, err
}

// SigningKeyQueries keeps the keys that seal the documents of organizations.
type SigningKeyQueries struct {
	q Querier
}

// NewSigningKeyQueries creates queries of keys.
func NewSigningKeyQueries(q Querier) *SigningKeyQueries {
	return &SigningKeyQueries{q: q}
}

// LockKeys makes changes of the keys of an organization go one after another, until the end of the
// transaction. It locks the organization, because the first key has no row yet.
func (q *SigningKeyQueries) LockKeys(ctx context.Context, orgID string) error {
	return changeOne(ctx, q.q, `SELECT 1 FROM organization WHERE id = $1 FOR NO KEY UPDATE`, orgID)
}

// ActiveKey returns the key that seals, with its private key. pgx.ErrNoRows if there is none.
func (q *SigningKeyQueries) ActiveKey(ctx context.Context, orgID string) (SigningKey, error) {
	var sealed string
	k, err := scanSigningKey(q.q.QueryRow(ctx, `
		SELECT `+signingKeyColumns+`, private_key FROM signing_key WHERE organization_id = $1 AND active
	`, orgID), &sealed)
	if err != nil {
		return SigningKey{}, err
	}
	private, err := openSecret("signing_key", k.ID, sealed)
	if err != nil {
		return SigningKey{}, err
	}
	k.PrivateKey = []byte(private)
	return k, nil
}

// SigningKey returns a key of the organization without its private key, pgx.ErrNoRows if there is none.
func (q *SigningKeyQueries) SigningKey(ctx context.Context, orgID, id string) (SigningKey, error) {
	return scanSigningKey(q.q.QueryRow(ctx, `SELECT `+signingKeyColumns+` FROM signing_key WHERE organization_id = $1 AND id = $2`, orgID, id))
}

// SigningKeys returns the keys of the organization without their private keys, the newest first.
func (q *SigningKeyQueries) SigningKeys(ctx context.Context, orgID string) ([]SigningKey, error) {
	rows, err := q.q.Query(ctx, `
		SELECT `+signingKeyColumns+` FROM signing_key WHERE organization_id = $1 ORDER BY created_at DESC, id
	`, orgID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (SigningKey, error) { return scanSigningKey(row) })
}

// AddActiveKey adds a key in the place of the active one, which stays as an old key. Call LockKeys before.
func (q *SigningKeyQueries) AddActiveKey(ctx context.Context, orgID string, k SigningKey) (SigningKey, error) {
	private, err := sealSecret(string(k.PrivateKey))
	if err != nil {
		return SigningKey{}, err
	}
	if err := q.endActive(ctx, orgID); err != nil {
		return SigningKey{}, err
	}
	saved, err := scanSigningKey(q.q.QueryRow(ctx, `
		INSERT INTO signing_key (organization_id, kind, name, cert_der, chain_der, private_key, fingerprint, not_before, not_after, active, created_by)
		VALUES ($1, $2, $3, $4, COALESCE($5::bytea[], '{}'), $6, $7, $8, $9, true, NULLIF($10, '')::uuid)
		RETURNING `+signingKeyColumns,
		orgID, k.Kind, k.Name, k.Cert, k.Chain, private, k.Fingerprint, k.NotBefore, k.NotAfter, k.CreatedBy))
	saved.PrivateKey = k.PrivateKey
	return saved, err
}

// ActivateKey puts an old key in the place of the active one. pgx.ErrNoRows if there is no such key.
// Call LockKeys before.
func (q *SigningKeyQueries) ActivateKey(ctx context.Context, orgID, id string) (SigningKey, error) {
	if err := q.endActive(ctx, orgID); err != nil {
		return SigningKey{}, err
	}
	return scanSigningKey(q.q.QueryRow(ctx, `
		UPDATE signing_key SET active = true WHERE organization_id = $1 AND id = $2 RETURNING `+signingKeyColumns, orgID, id))
}

func (q *SigningKeyQueries) endActive(ctx context.Context, orgID string) error {
	_, err := q.q.Exec(ctx, `UPDATE signing_key SET active = false WHERE organization_id = $1 AND active`, orgID)
	return err
}

// HasGenerated tells whether this server has made the certificate for any of its organizations. A loaded key
// also exists outside, so a signature with it can come from anywhere.
func (q *SigningKeyQueries) HasGenerated(ctx context.Context, fingerprint string) (bool, error) {
	var found bool
	err := q.q.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM signing_key WHERE fingerprint = $1 AND kind = 'generated')`, fingerprint).Scan(&found)
	return found, err
}
