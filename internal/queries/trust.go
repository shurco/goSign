package queries

import (
	"context"
	"crypto/x509"
	"errors"
	"fmt"
	"time"

	"github.com/digitorus/pkcs7"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/shurco/firmisto/internal/models"
)

// TrustQueries are the authorities that the verification of signatures trusts.
type TrustQueries struct {
	*pgxpool.Pool
}

// Roots returns the certificates of all lists. Without lists the pool is empty, and never nil: that
// would mean the certificates of the system.
func (q *TrustQueries) Roots(ctx context.Context) (*x509.CertPool, error) {
	rows, err := q.Query(ctx, `SELECT der FROM trust_list`)
	if err != nil {
		return nil, fmt.Errorf("read the trust lists: %w", err)
	}
	all, err := pgx.CollectRows(rows, pgx.RowTo[[]byte])
	if err != nil {
		return nil, fmt.Errorf("read the trust lists: %w", err)
	}
	roots := x509.NewCertPool()
	for _, der := range all {
		cert, err := pkcs7.ParseCertificate(der)
		if err != nil {
			return nil, fmt.Errorf("read a certificate of the trust lists: %w", err)
		}
		roots.AddCert(cert)
	}
	return roots, nil
}

// ReplaceList stores the certificates of a list instead of its old ones, in one transaction.
func (q *TrustQueries) ReplaceList(ctx context.Context, list string, certs []models.TrustCert) error {
	if len(certs) == 0 {
		return errors.New("a trust list without certificates")
	}
	return pgx.BeginFunc(ctx, q.Pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `DELETE FROM trust_list WHERE list = $1`, list); err != nil {
			return fmt.Errorf("delete the old trust list: %w", err)
		}
		_, err := tx.CopyFrom(ctx, pgx.Identifier{"trust_list"}, []string{"list", "name", "der"},
			pgx.CopyFromSlice(len(certs), func(i int) ([]any, error) { return []any{list, certs[i].Name, certs[i].DER}, nil }))
		if err != nil {
			return fmt.Errorf("store the trust list: %w", err)
		}
		return nil
	})
}

// TimeUpdateAdobeTL returns when the oldest list was stored, or nil if there is none.
func (q *TrustQueries) TimeUpdateAdobeTL(ctx context.Context) (*time.Time, error) {
	var oldest *time.Time
	err := q.QueryRow(ctx, `SELECT min(created_at) FROM trust_list`).Scan(&oldest)
	return oldest, err
}
