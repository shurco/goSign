// Package sealing seals finished documents with the key of their organization.
package sealing

import (
	"context"
	"crypto"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/hex"
	"encoding/pem"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/gofiber/fiber/v3"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/shurco/firmisto/internal/authz"
	"github.com/shurco/firmisto/internal/queries"
	"github.com/shurco/firmisto/pkg/utils/webutil"
)

const (
	kindGenerated = "generated"
	kindImported  = "imported"
)

var (
	// ErrKeyExpired stops the sealing: the organization has loaded a certificate, and nobody may
	// replace it with a self-signed one without a word.
	ErrKeyExpired = webutil.NewError(fiber.StatusUnprocessableEntity, webutil.CodeSigningKeyExpired,
		"The certificate has expired. Load a new one, or let Firmisto make one")

	errKeyNotFound = webutil.NewError(fiber.StatusNotFound, webutil.CodeNotFound, "Signing key not found")
)

// Keys are the keys of organizations. A key never leaves this package except in a Key, to sign.
type Keys struct {
	pool       *pgxpool.Pool
	now        func() time.Time
	newPrivate func() (*rsa.PrivateKey, error) // slow, so tests replace it
}

// Key is what seals a document.
type Key struct {
	Signer      crypto.Signer
	Cert        *x509.Certificate
	Chain       []*x509.Certificate // the issuer of Cert first, without the root
	Fingerprint string              // SHA-256 of Cert in lower case hex
}

// KeyInfo is what people may know about a key.
type KeyInfo struct {
	ID          string    `json:"id"`
	Kind        string    `json:"kind"` // generated or imported
	Name        string    `json:"name"`
	Subject     string    `json:"subject"`
	Issuer      string    `json:"issuer"`
	Fingerprint string    `json:"fingerprint"`
	NotBefore   time.Time `json:"not_before"`
	NotAfter    time.Time `json:"not_after"`
	CreatedAt   time.Time `json:"created_at"`
	Active      bool      `json:"active"`
}

// NewKeys creates the keys. now is time.Now if it is nil.
func NewKeys(pool *pgxpool.Pool, now func() time.Time) *Keys {
	if now == nil {
		now = time.Now
	}
	return &Keys{pool: pool, now: now, newPrivate: newPrivate}
}

// Active returns the key that seals the documents of the organization. The first document makes one,
// and an expired key that Firmisto has made is replaced. An expired one that was loaded is ErrKeyExpired.
func (k *Keys) Active(ctx context.Context, orgID string) (*Key, error) {
	saved, found, err := k.usable(ctx, k.queries(), orgID)
	if err != nil {
		return nil, err
	}
	if found {
		return openKey(saved)
	}

	made, err := k.generate(ctx, orgID) // takes a second, so it comes before the transaction
	if err != nil {
		return nil, err
	}
	err = k.change(ctx, orgID, func(q *queries.SigningKeyQueries) error {
		// Another document may have been faster. Then its key counts, and this one is thrown away.
		if saved, found, err = k.usable(ctx, q, orgID); err != nil || found {
			return err
		}
		saved, err = q.AddActiveKey(ctx, orgID, made)
		return err
	})
	if err != nil {
		return nil, fmt.Errorf("sealing: store the first key: %w", err)
	}
	return openKey(saved)
}

// CanSeal tells why documents of the organization cannot be sealed, and makes no key: nil also if the
// first document is to make one.
func (k *Keys) CanSeal(ctx context.Context, orgID string) error {
	saved, found, err := k.usable(ctx, k.queries(), orgID)
	if err != nil || !found {
		return err
	}
	_, err = openKey(saved)
	return err
}

// usable returns the active key. It is not found if Firmisto has to make one.
func (k *Keys) usable(ctx context.Context, q *queries.SigningKeyQueries, orgID string) (saved queries.SigningKey, found bool, err error) {
	saved, err = q.ActiveKey(ctx, orgID)
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		return saved, false, nil
	case err != nil:
		return saved, false, fmt.Errorf("sealing: read the active key: %w", err)
	case !k.expired(saved):
		return saved, true, nil
	case saved.Kind == kindImported:
		return saved, false, ErrKeyExpired
	default:
		return saved, false, nil
	}
}

// Generate makes a key with a self-signed certificate, which seals from now on.
func (k *Keys) Generate(ctx context.Context, p authz.Principal) (*KeyInfo, error) {
	made, err := k.generate(ctx, p.OrgID)
	if err != nil {
		return nil, err
	}
	return k.add(ctx, p, made)
}

// Import reads a PKCS#12 file with a key and its certificate, which seals from now on. The password
// is not stored. name is for the list of keys and can be empty.
func (k *Keys) Import(ctx context.Context, p authz.Principal, p12 []byte, password, name string) (*KeyInfo, error) {
	file, err := readKeyFile(ctx, p12, password)
	if err != nil {
		return nil, err
	}
	if err := file.check(k.now()); err != nil {
		return nil, err
	}
	loaded, err := newKey(kindImported, name, file)
	if err != nil {
		return nil, err
	}
	return k.add(ctx, p, loaded)
}

// add stores a key of a person in the place of the active one.
func (k *Keys) add(ctx context.Context, p authz.Principal, key queries.SigningKey) (*KeyInfo, error) {
	key.CreatedBy = p.UserID
	var saved queries.SigningKey
	err := k.change(ctx, p.OrgID, func(q *queries.SigningKeyQueries) (err error) {
		saved, err = q.AddActiveKey(ctx, p.OrgID, key)
		return err
	})
	if err != nil {
		return nil, fmt.Errorf("sealing: store a key: %w", err)
	}
	return infoOf(saved)
}

// Activate goes back to an older key.
func (k *Keys) Activate(ctx context.Context, p authz.Principal, id string) (*KeyInfo, error) {
	var saved queries.SigningKey
	err := k.change(ctx, p.OrgID, func(q *queries.SigningKeyQueries) (err error) {
		if saved, err = q.SigningKey(ctx, p.OrgID, id); err != nil {
			return err
		}
		if k.expired(saved) {
			return ErrKeyExpired
		}
		saved, err = q.ActivateKey(ctx, p.OrgID, id)
		return err
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, errKeyNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("sealing: activate a key: %w", err)
	}
	return infoOf(saved)
}

// List returns the keys of the organization, the newest first. Old keys stay in it.
func (k *Keys) List(ctx context.Context, orgID string) ([]KeyInfo, error) {
	saved, err := k.queries().SigningKeys(ctx, orgID)
	if err != nil {
		return nil, fmt.Errorf("sealing: list the keys: %w", err)
	}
	list := make([]KeyInfo, 0, len(saved))
	for _, key := range saved {
		info, err := infoOf(key)
		if err != nil {
			return nil, err
		}
		list = append(list, *info)
	}
	return list, nil
}

// Certificate returns the certificate of a key and its issuers in PEM.
func (k *Keys) Certificate(ctx context.Context, orgID, id string) ([]byte, error) {
	saved, err := k.queries().SigningKey(ctx, orgID, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, errKeyNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("sealing: read a certificate: %w", err)
	}
	var text []byte
	for _, der := range slices.Concat([][]byte{saved.Cert}, saved.Chain) {
		text = append(text, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})...)
	}
	return text, nil
}

// IssuedHere tells whether this server has made the certificate with this fingerprint. The private key of such
// a certificate never leaves the server, that of a loaded one can be anywhere.
func (k *Keys) IssuedHere(ctx context.Context, fingerprint string) (bool, error) {
	return k.queries().HasGenerated(ctx, fingerprint)
}

func (k *Keys) queries() *queries.SigningKeyQueries { return queries.NewSigningKeyQueries(k.pool) }

// change runs f in a transaction while nobody else can change the keys of the organization.
func (k *Keys) change(ctx context.Context, orgID string, f func(q *queries.SigningKeyQueries) error) error {
	return pgx.BeginFunc(ctx, k.pool, func(tx pgx.Tx) error {
		q := queries.NewSigningKeyQueries(tx)
		if err := q.LockKeys(ctx, orgID); err != nil {
			return err
		}
		return f(q)
	})
}

func (k *Keys) expired(key queries.SigningKey) bool { return k.now().After(key.NotAfter) }

// newKey is the row of a new key.
func newKey(kind, name string, file keyFile) (queries.SigningKey, error) {
	private, err := x509.MarshalPKCS8PrivateKey(file.signer)
	if err != nil {
		return queries.SigningKey{}, errors.New("sealing: the private key cannot be stored")
	}
	key := queries.SigningKey{
		Kind: kind, Name: name, Cert: file.cert.Raw, PrivateKey: private, Fingerprint: fingerprint(file.cert),
		NotBefore: file.cert.NotBefore, NotAfter: file.cert.NotAfter,
	}
	for _, issuer := range file.chain {
		key.Chain = append(key.Chain, issuer.Raw)
	}
	return key, nil
}

// openKey reads a stored key. The errors have no part of it.
func openKey(saved queries.SigningKey) (*Key, error) {
	private, err := x509.ParsePKCS8PrivateKey(saved.PrivateKey)
	signer, ok := private.(crypto.Signer)
	if err != nil || !ok {
		return nil, fmt.Errorf("sealing: the private key %s is damaged", saved.ID)
	}
	key := &Key{Signer: signer, Fingerprint: saved.Fingerprint}
	if key.Cert, err = x509.ParseCertificate(saved.Cert); err != nil {
		return nil, fmt.Errorf("sealing: certificate of the key %s: %w", saved.ID, err)
	}
	for _, der := range saved.Chain {
		issuer, err := x509.ParseCertificate(der)
		if err != nil {
			return nil, fmt.Errorf("sealing: chain of the key %s: %w", saved.ID, err)
		}
		key.Chain = append(key.Chain, issuer)
	}
	return key, nil
}

func infoOf(saved queries.SigningKey) (*KeyInfo, error) {
	cert, err := x509.ParseCertificate(saved.Cert)
	if err != nil {
		return nil, fmt.Errorf("sealing: certificate of the key %s: %w", saved.ID, err)
	}
	return &KeyInfo{
		ID: saved.ID, Kind: saved.Kind, Name: saved.Name, Subject: cert.Subject.String(), Issuer: cert.Issuer.String(),
		Fingerprint: saved.Fingerprint, NotBefore: saved.NotBefore, NotAfter: saved.NotAfter, CreatedAt: saved.CreatedAt, Active: saved.Active,
	}, nil
}

func fingerprint(cert *x509.Certificate) string {
	sum := sha256.Sum256(cert.Raw)
	return hex.EncodeToString(sum[:])
}
