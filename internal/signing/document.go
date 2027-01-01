package signing

import (
	"context"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/shurco/firmisto/internal/docform"
	"github.com/shurco/firmisto/internal/queries"
)

// Document is a document with its signers.
type Document struct {
	ID             string
	OrganizationID string
	TemplateID     string // empty for a document with its own form
	CreatedBy      string // empty for an API key
	Title          string
	Message        string
	Locale         string
	Status         string
	Form           *docform.Form // the frozen form, or the own form of a draft; nil for a draft with a template
	ExpiresAt      *time.Time
	ReminderDays   []int // days after an invitation, empty for no automatic reminders
	SentAt         *time.Time
	FinishedAt     *time.Time
	FileID         string // the finished file, empty until it is sealed
	CreatedAt      time.Time
	UpdatedAt      time.Time
	Signers        []Signer // in the order of signing

	// What a program has said about its document.
	ExternalID string
	Metadata   map[string]any

	news       []news // the events that announce has to pass on
	sealFailed bool   // nobody tries to make the finished file any more
}

// Signer is a person who signs. The token of the link is not here and never will be.
type Signer struct {
	ID       string
	RoleID   string
	Position int
	Name     string
	Email    string
	Phone    string
	Status   string
	Delivery string
	IP       string // of the last thing they did
	Location string // where they signed or declined

	InvitedAt  *time.Time
	OpenedAt   *time.Time
	SignedAt   *time.Time
	DeclinedAt *time.Time
	// DeclineReason is empty if the signer gave none.
	DeclineReason string

	tokenVersion int
	tokenHash    []byte // nil in a draft
	valuesHash   []byte // of the signed answers
}

// getsEmails tells whether we email the link to the signer.
func (s Signer) getsEmails() bool { return s.Delivery == deliveryEmail && s.Email != "" }

// currentGroup is the position whose turn it is: the smallest one where somebody has not signed.
// It is 0 if everybody has.
func (d *Document) currentGroup() int {
	group := 0
	for _, signer := range d.Signers {
		if signer.Status != SignerSigned && (group == 0 || signer.Position < group) {
			group = signer.Position
		}
	}
	return group
}

// late tells whether the deadline has passed, in any state.
func (d *Document) late(now time.Time) bool { return d.ExpiresAt != nil && !now.Before(*d.ExpiresAt) }

// overdue tells whether the deadline has passed and nobody has stored it yet.
func (d *Document) overdue(now time.Time) bool { return d.Status == DocumentSent && d.late(now) }

// signer finds a signer by the id, nil if the document has no such signer.
func (d *Document) signer(id string) *Signer {
	i := slices.IndexFunc(d.Signers, func(signer Signer) bool { return strings.EqualFold(signer.ID, id) })
	if i < 0 {
		return nil
	}
	return &d.Signers[i]
}

// Document reads a document of the organization.
func (s *Service) Document(ctx context.Context, orgID, docID string) (*Document, error) {
	return loadDocument(ctx, s.pool, orgID, docID)
}

// loadDocument reads a document of the organization, else it gives errNotFound.
func loadDocument(ctx context.Context, q queries.Querier, orgID, docID string) (*Document, error) {
	return readDocument(ctx, q, orgID, docID, "")
}

// lockDocument is loadDocument that lets nobody else change the document until the end of the
// transaction. Every change begins with it: the signers are read after the lock was given.
func lockDocument(ctx context.Context, tx pgx.Tx, orgID, docID string) (*Document, error) {
	return readDocument(ctx, tx, orgID, docID, "FOR UPDATE")
}

// lockForJob is lockDocument for a job, whose payload names no organization.
func lockForJob(ctx context.Context, tx pgx.Tx, docID string) (*Document, error) {
	return readForJob(ctx, tx, docID, "FOR UPDATE")
}

func readForJob(ctx context.Context, tx pgx.Tx, docID, locking string) (*Document, error) {
	var orgID string
	if err := tx.QueryRow(ctx, `SELECT organization_id::text FROM document WHERE id = $1`, docID).Scan(&orgID); err != nil {
		return nil, notFound(err)
	}
	return readDocument(ctx, tx, orgID, docID, locking)
}

func readDocument(ctx context.Context, q queries.Querier, orgID, docID, locking string) (*Document, error) {
	var d Document
	err := q.QueryRow(ctx, `
		SELECT id::text, organization_id::text, coalesce(template_id::text, ''), coalesce(created_by::text, ''),
			title, message, locale, status, snapshot, expires_at, sent_at, finished_at, coalesce(file_id::text, ''),
			created_at, updated_at, external_id, metadata, reminder_days
		FROM document WHERE id = $1 AND organization_id = $2
	`+locking, docID, orgID).Scan(&d.ID, &d.OrganizationID, &d.TemplateID, &d.CreatedBy,
		&d.Title, &d.Message, &d.Locale, &d.Status, &d.Form, &d.ExpiresAt, &d.SentAt, &d.FinishedAt, &d.FileID,
		&d.CreatedAt, &d.UpdatedAt, &d.ExternalID, &d.Metadata, &d.ReminderDays)
	if err != nil {
		return nil, notFound(err)
	}

	rows, err := q.Query(ctx, `
		SELECT id::text, role_id, position, name, email, phone, status, delivery, ip, location,
			invited_at, opened_at, signed_at, declined_at, decline_reason, token_version, token_hash, values_sha256
		FROM signer WHERE document_id = $1 ORDER BY position, role_id
	`, d.ID)
	if err != nil {
		return nil, err
	}
	d.Signers, err = pgx.CollectRows(rows, func(row pgx.CollectableRow) (s Signer, err error) {
		err = row.Scan(&s.ID, &s.RoleID, &s.Position, &s.Name, &s.Email, &s.Phone, &s.Status, &s.Delivery, &s.IP, &s.Location,
			&s.InvitedAt, &s.OpenedAt, &s.SignedAt, &s.DeclinedAt, &s.DeclineReason, &s.tokenVersion, &s.tokenHash, &s.valuesHash)
		return s, err
	})
	if err != nil {
		return nil, err
	}
	if d.Status == DocumentCompleted && d.FileID == "" {
		if d.sealFailed, err = hasGivenUp(ctx, q, d.ID); err != nil {
			return nil, err
		}
	}
	return &d, nil
}
