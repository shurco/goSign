package signing

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"slices"
	"strconv"

	"github.com/jackc/pgx/v5"

	"github.com/shurco/firmisto/internal/authz"
	"github.com/shurco/firmisto/internal/queries"
	"github.com/shurco/firmisto/internal/secrets"
)

// signerToken is the secret part of the link of a signer. It is calculated from the key of the
// server and not stored, so the link can be shown again. A new version makes the old link dead.
func signerToken(signerID string, version int) string {
	return base64.RawURLEncoding.EncodeToString(secrets.MAC("signer-token", []byte(signerID+":"+strconv.Itoa(version))))
}

// hashToken is what the database has to find a signer by the token.
func hashToken(token string) []byte {
	sum := sha256.Sum256([]byte(token))
	return sum[:]
}

// Link gives the address where a signer of a sent document signs. It is the one from the email. The
// journal keeps that the sender had it, and could open the document in place of the signer.
func (s *Service) Link(ctx context.Context, p authz.Principal, signerID string, m Meta) (string, error) {
	var token string
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		doc, signer, err := lockSigner(ctx, tx, p.OrgID, signerID)
		if err != nil {
			return err
		}
		if doc.SentAt == nil { // also a draft that was withdrawn: its link would open nothing
			return documentErrors[doc.Status]
		}
		if token, err = currentToken(ctx, tx, signer); err != nil {
			return err
		}
		who, err := loadActor(ctx, tx, p)
		if err != nil {
			return err
		}
		return doc.record(ctx, tx, entry{
			Type: EventSignerLinkIssued, SignerID: signer.ID, At: s.opts.Now(), Actor: who, Meta: m,
		})
	})
	if err != nil {
		return "", err
	}
	return s.link(token), nil
}

// link is the address where the signer with this token signs.
func (s *Service) link(token string) string { return s.opts.AppURL + "/s/" + token }

// token is the token that opens the document now. It is false for a draft, and after a change of the
// key of the server: the old token still works, but cannot be calculated again. The journal does not
// hear of it, so outside of this package everybody calls Link.
func (s Signer) token() (string, bool) {
	token := signerToken(s.ID, s.tokenVersion)
	return token, bytes.Equal(hashToken(token), s.tokenHash)
}

// currentToken is token that makes a new one if the old one cannot be calculated again. The old one
// works until then.
func currentToken(ctx context.Context, tx pgx.Tx, signer *Signer) (string, error) {
	if token, ok := signer.token(); ok {
		return token, nil
	}
	return setToken(ctx, tx, signer.ID, signer.tokenVersion+1)
}

// readByToken finds the signer who has the link with this token, and the document. An unknown token
// gives errNotFound. The locking is the one of readDocument.
func readByToken(ctx context.Context, q queries.Querier, token, locking string) (*Document, *Signer, error) {
	hash := hashToken(token)
	var orgID, docID string
	err := q.QueryRow(ctx, `
		SELECT d.organization_id::text, d.id::text FROM signer s JOIN document d ON d.id = s.document_id WHERE s.token_hash = $1
	`, hash).Scan(&orgID, &docID)
	if err != nil {
		return nil, nil, notFound(err)
	}
	doc, err := readDocument(ctx, q, orgID, docID, locking)
	if err != nil {
		return nil, nil, err
	}
	i := slices.IndexFunc(doc.Signers, func(signer Signer) bool { return bytes.Equal(signer.tokenHash, hash) })
	if i < 0 { // the signer has got a new link while this request was waiting for the lock
		return nil, nil, errNotFound
	}
	return doc, &doc.Signers[i], nil
}

// OrganizationOfToken returns the organization of the document that the link with this token opens,
// empty if there is no such link.
func (s *Service) OrganizationOfToken(ctx context.Context, token string) (string, error) {
	var orgID string
	err := s.pool.QueryRow(ctx, `
		SELECT d.organization_id::text FROM signer s JOIN document d ON d.id = s.document_id WHERE s.token_hash = $1
	`, hashToken(token)).Scan(&orgID)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", nil
	}
	return orgID, err
}

// lockSigner locks the document of a signer and returns both.
func lockSigner(ctx context.Context, tx pgx.Tx, orgID, signerID string) (*Document, *Signer, error) {
	var docID string
	err := tx.QueryRow(ctx, `
		SELECT s.id::text, d.id::text FROM signer s JOIN document d ON d.id = s.document_id
		WHERE s.id = $1 AND d.organization_id = $2
	`, signerID, orgID).Scan(&signerID, &docID)
	if err != nil {
		return nil, nil, notFound(err)
	}
	doc, err := lockDocument(ctx, tx, orgID, docID)
	if err != nil {
		return nil, nil, err
	}
	signer := doc.signer(signerID)
	if signer == nil { // the draft was changed while this transaction was waiting
		return nil, nil, errNotFound
	}
	return doc, signer, nil
}
