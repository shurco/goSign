package signing

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
)

// Event is one line of the journal of a document. Body is the exact text that was hashed.
type Event struct {
	DocumentID     string
	Seq            int // from 1, without gaps
	Type           string
	SignerID       string // empty if the event is not about a signer
	At             time.Time
	Body           json.RawMessage
	PrevHash, Hash []byte
}

// ChainReport is the result of VerifyChain.
type ChainReport struct {
	OK       bool
	Events   int
	Head     []byte // the hash of the last event, only if OK
	BrokenAt int    // the number of the event that does not fit, or after which the state does not fit
	Reason   string // one of the Reason constants
}

// Reasons of a broken chain.
const (
	ReasonSequence       = "sequence"        // an event is missing
	ReasonPrevHash       = "prev_hash"       // the event does not follow the one before it
	ReasonHash           = "hash"            // the text of the event was changed
	ReasonColumns        = "columns"         // the columns differ from the text
	ReasonTransition     = "transition"      // the event cannot happen at this point
	ReasonSnapshot       = "snapshot"        // the form is not the one that was sent
	ReasonSigners        = "signers"         // the signers, their roles or their order are not the ones of the sending
	ReasonValues         = "values"          // the answers are not the ones that were signed
	ReasonConsent        = "consent"         // the consent is not the one that was given
	ReasonFile           = "file"            // the finished file is not the one that was sealed, or only one of file and event is there
	ReasonDocumentStatus = "document_status" // the state of the document does not follow from the events
	ReasonSignerStatus   = "signer_status"   // the same for a signer
)

const bodyVersion = 2

// body is the JSON of an event. A key that changes or goes needs a new version, because old
// events stay.
type body struct {
	Version    int             `json:"v"`
	DocumentID string          `json:"document_id"`
	Seq        int             `json:"seq"`
	Type       string          `json:"type"`
	At         time.Time       `json:"at"` // UTC
	Actor      actor           `json:"actor"`
	SignerID   string          `json:"signer_id"`
	IP         string          `json:"ip"`
	Location   string          `json:"location"`
	UserAgent  string          `json:"ua"`
	Data       json.RawMessage `json:"data"`
}

// actor is who did it. Kind is the kind of an authz.Principal or one of the two below.
type actor struct {
	Kind  string `json:"kind"`
	ID    string `json:"id"`
	Name  string `json:"name"`
	Email string `json:"email"`
	KeyID string `json:"key_id"` // of an API key. It stays here when the key is deleted
}

const (
	actorSigner = "signer"
	actorSystem = "system" // a job, for example when the deadline has passed
)

// sentData is the data of document.sent: what was sent and to whom. The hash is in hex. Signers
// has every signer of the document.
type sentData struct {
	SnapshotSHA256 string       `json:"snapshot_sha256"`
	Signers        []sentSigner `json:"signers"`
}

// sentSigner is a signer at the moment of sending. The id is as the database gives it. The id, the
// role and the position never change after that. Name and email can, with signer.changed.
type sentSigner struct {
	ID       string `json:"id"`
	RoleID   string `json:"role_id"`
	Position int    `json:"position"`
	Name     string `json:"name"`
	Email    string `json:"email"`
}

// signedData is the data of signer.signed. The hash is in hex.
type signedData struct {
	ValuesSHA256 string          `json:"values_sha256"`
	Consent      acceptedConsent `json:"consent"`
}

// completedData is the data of document.completed: the brand that the page of signatures has, as it
// was at this moment. A later change of the brand changes no finished file.
type completedData struct {
	Brand Brand `json:"brand"`
}

// Brand is the brand of the organization when a document was completed.
type Brand struct {
	Name  string `json:"name"` // of the brand, or of the organization
	Color string `json:"color,omitzero"`
	// The logo is a file of the organization, both empty without one. The hash is in hex. The file
	// is kept until the finished file of the document is there, see the branding handler.
	LogoFileID string `json:"logo_file_id,omitzero"`
	LogoSHA256 string `json:"logo_sha256,omitzero"`
}

// reasonData is the data of signer.declined, document.declined, document.voided and
// document.seal_failed.
type reasonData struct {
	Reason string `json:"reason"`
}

// changedData is the data of signer.changed.
type changedData struct {
	Old contact `json:"old"`
	New contact `json:"new"`
}

// notifiedData is the data of signer.notified. The address can change later.
type notifiedData struct {
	Template string `json:"template"`
	Email    string `json:"email"`
}

// deadlineData is the data of document.deadline_changed. Null is no deadline.
type deadlineData struct {
	From *time.Time `json:"from"`
	To   *time.Time `json:"to"`
}

// contact is what the name and the address of a signer were.
type contact struct {
	Name  string `json:"name" validate:"required,max=255"`
	Email string `json:"email" validate:"required,max=254,email"`
}

// hashEvent is SHA-256 over the hash of the event before, 32 zero bytes for the first one, and
// the text of the body.
func hashEvent(prev, body []byte) []byte {
	h := sha256.New()
	h.Write(prev)
	h.Write(body)
	return h.Sum(nil)
}

// oneMoment lets all queries see the same moment, else a signature that comes meanwhile looks like a break.
var oneMoment = pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly}

// VerifyChain checks the journal of a document, and the form, the answers, the finished file and the
// states against it. The bytes of the file are compared with its row whenever somebody opens it. A broken chain is a report and not an error.
func (s *Service) VerifyChain(ctx context.Context, orgID, docID string) (ChainReport, error) {
	var c chain
	err := pgx.BeginTxFunc(ctx, s.pool, oneMoment, func(tx pgx.Tx) (err error) {
		c, err = loadChain(ctx, tx, orgID, docID)
		return err
	})
	if err != nil {
		return ChainReport{}, fmt.Errorf("signing: verify the journal: %w", notFound(err))
	}
	return c.verify(), nil
}

// digest is the hash stored beside a text and the hash of the text as it is now, nil without a text.
type digest struct{ stored, actual []byte }

func (d digest) is(want string) bool {
	return d.actual != nil && bytes.Equal(d.stored, d.actual) && hex.EncodeToString(d.actual) == want
}

// chain is a journal with what it must agree with.
type chain struct {
	docID    string
	status   string
	snapshot digest
	file     []byte // SHA-256 of the finished file, nil without one
	signers  map[string]chainSigner
	events   []chainEvent
}

type chainSigner struct {
	status   string
	roleID   string
	position int
	values   digest
	consent  *acceptedConsent // nil until the signature
}

type chainEvent struct {
	Event
	sameOrg bool // the organization of the event is the one of the document
}

func (c chain) verify() ChainReport {
	broken := func(at int, reason string) ChainReport {
		return ChainReport{Events: len(c.events), BrokenAt: at, Reason: reason}
	}
	if len(c.events) == 0 {
		return broken(1, ReasonSequence)
	}

	now := state{signers: make(map[string]string, len(c.signers))}
	for id := range c.signers {
		now.signers[id] = SignerWaiting
	}
	head := make([]byte, sha256.Size)
	for i, e := range c.events {
		if reason := c.fault(e, i+1, head); reason != "" {
			return broken(i+1, reason)
		}
		if !now.apply(e.Type, e.SignerID) {
			return broken(i+1, ReasonTransition)
		}
		head = e.Hash
	}

	if now.sealed != (c.file != nil) {
		return broken(len(c.events), ReasonFile)
	}
	if now.document != c.status {
		return broken(len(c.events), ReasonDocumentStatus)
	}
	for id, signer := range c.signers {
		if now.signers[id] != signer.status {
			return broken(len(c.events), ReasonSignerStatus)
		}
	}
	return ChainReport{OK: true, Events: len(c.events), Head: head}
}

// fault is the reason why an event does not fit at the place seq after the hash prev, or empty.
func (c chain) fault(e chainEvent, seq int, prev []byte) string {
	switch {
	case e.Seq != seq:
		return ReasonSequence
	case !bytes.Equal(e.PrevHash, prev):
		return ReasonPrevHash
	case !bytes.Equal(e.Hash, hashEvent(prev, e.Body)):
		return ReasonHash
	}

	var b body
	if json.Unmarshal(e.Body, &b) != nil || !e.sameOrg || b.Version != bodyVersion || b.DocumentID != c.docID ||
		b.Seq != e.Seq || b.Type != e.Type || b.SignerID != e.SignerID || !b.At.Equal(e.At) {
		return ReasonColumns
	}

	switch e.Type {
	case EventDocumentSent:
		var data sentData
		if json.Unmarshal(b.Data, &data) != nil || !c.snapshot.is(data.SnapshotSHA256) {
			return ReasonSnapshot
		}
		if !c.hasSigners(data.Signers) {
			return ReasonSigners
		}
	case EventSignerSigned:
		var data signedData
		signer := c.signers[e.SignerID]
		if json.Unmarshal(b.Data, &data) != nil || !signer.values.is(data.ValuesSHA256) {
			return ReasonValues
		}
		if signer.consent == nil || *signer.consent != data.Consent {
			return ReasonConsent
		}
	case EventDocumentSealed:
		var data Sealed
		if json.Unmarshal(b.Data, &data) != nil || data.SHA256 != hex.EncodeToString(c.file) {
			return ReasonFile
		}
	}
	return ""
}

// hasSigners tells whether the signers are exactly the ones that the document was sent to.
func (c chain) hasSigners(sent []sentSigner) bool {
	seen := map[string]bool{}
	for _, s := range sent {
		row, found := c.signers[s.ID]
		if !found || seen[s.ID] || row.roleID != s.RoleID || row.position != s.Position {
			return false
		}
		seen[s.ID] = true
	}
	return len(sent) == len(c.signers)
}
