package export

import (
	"encoding/hex"
	"time"

	"github.com/shurco/firmisto/internal/signing"
)

// journal is events.json. Body is the exact text that was hashed, so that anybody can check the chain.
type journal struct {
	DocumentID string  `json:"document_id"`
	Intact     bool    `json:"intact"`              // whether the journal still fitted the document at the export
	BrokenAt   int     `json:"broken_at,omitempty"` // the number of the first event that does not
	Reason     string  `json:"reason,omitempty"`
	Events     []event `json:"events"`
}

type event struct {
	Seq      int       `json:"seq"`
	Type     string    `json:"type"`
	At       time.Time `json:"at"`
	PrevHash string    `json:"prev_hash"`
	Hash     string    `json:"hash"` // SHA-256 over the bytes of prev_hash and the text of body
	Body     string    `json:"body"`
}

func journalOf(a *signing.Archive) journal {
	j := journal{
		DocumentID: a.Document.ID, Intact: a.Chain.OK, BrokenAt: a.Chain.BrokenAt, Reason: a.Chain.Reason,
		Events: make([]event, len(a.Events)),
	}
	for i, e := range a.Events {
		j.Events[i] = event{
			Seq: e.Seq, Type: e.Type, At: e.At.UTC(), PrevHash: hex.EncodeToString(e.PrevHash), Hash: hex.EncodeToString(e.Hash),
			Body: string(e.Body),
		}
	}
	return j
}

// record is fields.json: who was asked what, what those who have signed answered, and what the sender has
// stored with the document.
type record struct {
	DocumentID string         `json:"document_id"`
	Title      string         `json:"title"`
	Metadata   map[string]any `json:"metadata,omitempty"`
	Signers    []signer       `json:"signers"`
	Fields     []field        `json:"fields"`
}

type signer struct {
	ID       string     `json:"id"`
	RoleID   string     `json:"role_id"`
	Name     string     `json:"name"`
	Email    string     `json:"email"`
	Phone    string     `json:"phone"`
	Status   string     `json:"status"`
	SignedAt *time.Time `json:"signed_at"`
}

type field struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Type   string `json:"type"`
	RoleID string `json:"role_id"`
	Value  any    `json:"value"` // null without an answer
}

func fieldsOf(a *signing.Archive) record {
	doc := a.Document
	r := record{DocumentID: doc.ID, Title: doc.Title, Metadata: doc.Metadata, Signers: make([]signer, len(doc.Signers)), Fields: []field{}}
	for i, s := range doc.Signers {
		r.Signers[i] = signer{
			ID: s.ID, RoleID: s.RoleID, Name: s.Name, Email: s.Email, Phone: s.Phone, Status: s.Status, SignedAt: s.SignedAt,
		}
	}
	if doc.Form == nil { // a draft that takes the form of its template when it is sent
		return r
	}
	for _, f := range doc.Form.Fields {
		r.Fields = append(r.Fields, field{ID: f.ID, Name: f.Name, Type: f.Type, RoleID: f.RoleID, Value: a.Values[f.ID]})
	}
	return r
}
