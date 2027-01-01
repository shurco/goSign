// Package signing is the only code that changes a document: it creates and sends it, lets
// people sign it, ends it and publishes its finished file. Every step is written to the journal of the document.
//
// The journal is a chain: each event has a hash over its text and over the hash of the event
// before it, and VerifyChain compares the chain with the document. Until a document is completed
// this finds a change made in the database past the application, but not one by the owner of the
// server, who can calculate the whole chain again. The page of signatures has the number and the hash
// of document.completed, and the seal of the file fixes them, and with them every event up to that one.
//
// What comes later, as signer.notified or document.sealed, is open. The end of a journal can be cut
// without a trace if the events there changed no state.
//
// VerifyChain compares the form, the signers with their roles and order, the answers, the consents, the
// hash of the finished file and the states. It does not compare the other columns: title, message and deadline of the document, and
// name, address, IP address, place and times of a signer. The columns are the last state for lists and
// emails. Evidence is what the events say, except for the message and the deadline of the sending, which no
// event has: only a later change of the deadline has one. The finished file shows nothing else.
package signing

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/gofiber/fiber/v3"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/shurco/firmisto/internal/files"
	"github.com/shurco/firmisto/internal/queries"
	"github.com/shurco/firmisto/pkg/utils/webutil"
)

// States of a document.
const (
	DocumentDraft     = "draft"
	DocumentSent      = "sent"
	DocumentCompleted = "completed"
	DocumentDeclined  = "declined"
	DocumentExpired   = "expired"
	DocumentVoided    = "voided"
)

// DocumentStates are all the states of a document.
var DocumentStates = []string{
	DocumentDraft, DocumentSent, DocumentCompleted, DocumentDeclined, DocumentExpired, DocumentVoided,
}

// States of a signer. They stay as they are when the document is closed.
const (
	SignerWaiting  = "waiting"
	SignerInvited  = "invited"
	SignerOpened   = "opened"
	SignerSigned   = "signed"
	SignerDeclined = "declined"
)

// Events that also go to webhooks.
const (
	EventDocumentCreated   = "document.created"
	EventDocumentSent      = "document.sent"
	EventDocumentCompleted = "document.completed"
	EventDocumentDeclined  = "document.declined"
	EventDocumentExpired   = "document.expired"
	EventDocumentVoided    = "document.voided"
	EventDocumentSealed    = "document.sealed" // the finished file is there
	EventSignerOpened      = "signer.opened"
	EventSignerSigned      = "signer.signed"
	EventSignerDeclined    = "signer.declined"
)

// WebhookEvents are the events above.
var WebhookEvents = []string{
	EventDocumentCreated, EventDocumentSent, EventDocumentCompleted, EventDocumentDeclined, EventDocumentExpired,
	EventDocumentVoided, EventDocumentSealed, EventSignerOpened, EventSignerSigned, EventSignerDeclined,
}

// Events that stay in the journal.
const (
	EventDocumentSealFailed = "document.seal_failed" // nobody tries again until somebody asks for it
	EventSignerInvited      = "signer.invited"       // the turn of the signer has come, or another person has got the place
	EventSignerNotified     = "signer.notified"      // the mail server took the email
	EventSignerReminded     = "signer.reminded"
	EventSignerChanged      = "signer.changed"
	EventSignerLinkIssued   = "signer.link_issued"

	EventDocumentDeadlineChanged = "document.deadline_changed"
)

var errNotFound = webutil.NewError(fiber.StatusNotFound, webutil.CodeNotFound, "Document not found")

// Options are what the service needs from the program around it.
type Options struct {
	AppURL string           // where every link leads, never the address of a request
	Now    func() time.Time // time.Now if nil
	// Pages returns those of the ids that are pages of the organization, with their hash and size, for
	// Create and Send. The table file if nil.
	Pages func(ctx context.Context, orgID string, ids []string) (map[string]queries.File, error)
	Files *files.Store // keeps the files of signers, for Attach and UpdateSigner
}

// Service changes documents.
type Service struct {
	pool *pgxpool.Pool
	opts Options
}

// New creates the service.
func New(pool *pgxpool.Pool, o Options) *Service {
	if o.Now == nil {
		o.Now = time.Now
	}
	if o.Pages == nil {
		o.Pages = queries.NewFileQueries(pool).Pages
	}
	return &Service{pool: pool, opts: o}
}

// Meta is where a request came from.
type Meta struct{ IP, UserAgent, Location string }

// MetaOf is where this request came from.
func MetaOf(c fiber.Ctx) Meta { return Meta{IP: c.IP(), UserAgent: c.Get(fiber.HeaderUserAgent)} }

// maxMeta is the longest text of Meta in bytes.
const maxMeta = 512

// Clean makes the texts fit for the database: a client can send any bytes in a header, and
// PostgreSQL refuses some of them.
func (m Meta) Clean() Meta {
	for _, text := range []*string{&m.IP, &m.UserAgent, &m.Location} {
		valid := strings.ToValidUTF8(strings.ReplaceAll(*text, "\x00", ""), "")
		*text = strings.ToValidUTF8(valid[:min(len(valid), maxMeta)], "")
	}
	return m
}

// maxReason is the longest reason of a refusal in characters: it stays in the journal for good.
const maxReason = 1000

// cleanReason checks why somebody declines or withdraws a document.
func cleanReason(text string) (string, error) {
	text = strings.TrimSpace(text)
	if utf8.RuneCountInString(text) > maxReason || strings.ContainsRune(text, 0) {
		return "", fiber.NewError(fiber.StatusBadRequest, fmt.Sprintf("The reason is longer than %d characters or has a character that cannot be stored", maxReason))
	}
	return text, nil
}

// notFound turns the errors for a missing row, and for an id that is not a UUID, into a 404. It is only
// for a query that looks for ids: PostgreSQL has the same code for broken JSON and other values.
func notFound(err error) error {
	pgErr, ok := errors.AsType[*pgconn.PgError](err)
	if errors.Is(err, pgx.ErrNoRows) || ok && pgErr.Code == "22P02" {
		return errNotFound
	}
	return err
}
