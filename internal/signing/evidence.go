package signing

import (
	"cmp"
	"context"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/shurco/firmisto/internal/authz"
	"github.com/shurco/firmisto/internal/docform"
	"github.com/shurco/firmisto/pkg/pdf/audit"
)

// Evidence is what the finished file is made of. All of it is from the form that was sent, from the
// answers and from the events, after VerifyChain has checked them. No column can change the file.
type Evidence struct {
	Document *Document
	Form     docform.Form
	Values   map[string]any // the answers of all signers by field id
	Page     audit.Input    // the page of signatures, still without VerifyURL and without Brand
	// Brand is the one of document.completed, nil for a document that was completed without it.
	Brand *Brand
}

// Evidence reads what the file of a completed document is made of. The error is ErrHasFile if the
// document has its file, and ErrJournalBroken if something was changed past the application.
func (s *Service) Evidence(ctx context.Context, docID string) (evidence *Evidence, err error) {
	err = pgx.BeginTxFunc(ctx, s.pool, oneMoment, func(tx pgx.Tx) error {
		doc, err := readForJob(ctx, tx, docID, "") // without a lock: the emails write to the journal meanwhile
		if err != nil {
			return err
		}
		if doc.FileID != "" {
			return ErrHasFile
		}
		if err := checkState(doc.Status, DocumentCompleted); err != nil {
			return err
		}
		c, err := loadChain(ctx, tx, doc.OrganizationID, doc.ID)
		if err != nil {
			return err
		}
		if report := c.verify(); !report.OK {
			return fmt.Errorf("%w at event %d: %s", ErrJournalBroken, report.BrokenAt, report.Reason)
		}
		values, err := loadOthers(ctx, tx, doc.ID, "")
		if err != nil {
			return err
		}
		page, err := newAuditPage(doc.ID, *doc.Form, values, c.events)
		if err != nil {
			return err
		}
		brand, err := completedBrand(c.events)
		evidence = &Evidence{Document: doc, Form: *doc.Form, Values: values, Page: page, Brand: brand}
		return err
	})
	if err != nil {
		return nil, fmt.Errorf("signing: read the evidence: %w", err)
	}
	return evidence, nil
}

// completedBrand is the brand that document.completed has, nil if it has none. The events must have
// passed the check of the chain.
func completedBrand(events []chainEvent) (*Brand, error) {
	i := slices.IndexFunc(events, func(e chainEvent) bool { return e.Type == EventDocumentCompleted })
	if i < 0 {
		return nil, nil
	}
	var b body
	var data *completedData // null in the events from before the brand was kept
	err := json.Unmarshal(events[i].Body, &b)
	if err == nil && len(b.Data) > 0 {
		err = json.Unmarshal(b.Data, &data)
	}
	if err != nil {
		return nil, fmt.Errorf("event %d: %w", events[i].Seq, err)
	}
	if data == nil {
		return nil, nil
	}
	return &data.Brand, nil
}

// auditPage fills the page of signatures with one event after another.
type auditPage struct {
	audit.Input
	form    docform.Form
	values  map[string]any
	signers map[string]*audit.Signer // by id, they are the ones of Input
}

// newAuditPage reads the events up to document.completed. The events must have passed the check of the chain.
func newAuditPage(docID string, form docform.Form, values map[string]any, events []chainEvent) (audit.Input, error) {
	p := &auditPage{Input: audit.Input{Title: form.Title, DocumentID: docID}, form: form, values: values}
	for _, e := range events {
		var b body
		err := json.Unmarshal(e.Body, &b)
		if err == nil {
			err = p.add(e.Event, b)
		}
		if err != nil {
			return audit.Input{}, fmt.Errorf("event %d: %w", e.Seq, err)
		}
		if e.Type == EventDocumentCompleted {
			p.Completed = p.Events[len(p.Events)-1]
			break
		}
	}
	return p.Input, nil
}

func (p *auditPage) add(e Event, b body) error {
	p.Events = append(p.Events, audit.Event{
		Seq: e.Seq, Type: e.Type, Who: b.Actor.label(), System: b.Actor.Kind == actorSystem, IP: b.IP, At: e.At, Hash: hex.EncodeToString(e.Hash),
	})
	signer := p.signers[e.SignerID]
	switch e.Type {
	case EventDocumentSent:
		var data sentData
		if err := json.Unmarshal(b.Data, &data); err != nil {
			return err
		}
		return p.addSigners(data)
	case EventSignerInvited:
		if signer.SentAt.IsZero() {
			signer.SentAt = e.At
		}
	case EventSignerOpened:
		signer.OpenedAt = e.At
	case EventSignerChanged:
		var data changedData
		if err := json.Unmarshal(b.Data, &data); err != nil {
			return err
		}
		if b.Actor.Kind != actorSigner && data.New != data.Old { // another person has got the place
			signer.SentAt, signer.OpenedAt = time.Time{}, time.Time{}
		}
		signer.Name, signer.Email = data.New.Name, data.New.Email
	case EventSignerSigned:
		var data signedData
		if err := json.Unmarshal(b.Data, &data); err != nil {
			return err
		}
		signer.SignedAt, signer.IP, signer.Location = e.At, b.IP, b.Location
		signer.Consent = fmt.Sprintf("Agreed to version %s of the text, language %s", data.Consent.Version, data.Consent.Locale)
	}
	return nil
}

func (p *auditPage) addSigners(sent sentData) error {
	p.FormSHA256 = sent.SnapshotSHA256
	p.Signers = make([]audit.Signer, len(sent.Signers))
	p.signers = make(map[string]*audit.Signer, len(sent.Signers))
	for i, s := range sent.Signers {
		picture, number, err := p.signature(s.RoleID)
		if err != nil {
			return err
		}
		role := slices.IndexFunc(p.form.Roles, func(role docform.Role) bool { return role.ID == s.RoleID })
		if role < 0 {
			return fmt.Errorf("the form has no role %q", s.RoleID)
		}
		p.Signers[i] = audit.Signer{
			Name: s.Name, Email: s.Email, Role: p.form.Roles[role].Name, Signature: picture, SignatureID: number, Files: p.files(s.RoleID),
		}
		p.signers[s.ID] = &p.Signers[i]
	}
	return nil
}

// files are those that the role has attached.
func (p *auditPage) files(roleID string) (attached []audit.File) {
	for _, field := range p.form.Fields {
		if file, ok := docform.AttachmentOf(p.values[field.ID]); ok && field.RoleID == roleID && field.Type == docform.TypeFile {
			attached = append(attached, audit.File{Name: file.Name, SHA256: file.SHA256})
		}
	}
	return attached
}

// signature is the picture that stands for the person on the page, with its number: a signature, else initials,
// else a stamp, the first of its kind that the role has given. There may be none.
func (p *auditPage) signature(roleID string) (picture []byte, number string, err error) {
	for _, kind := range []string{docform.TypeSignature, docform.TypeInitials, docform.TypeStamp} {
		for _, field := range p.form.Fields {
			url, _ := p.values[field.ID].(string)
			if field.RoleID != roleID || field.Type != kind || url == "" {
				continue
			}
			number, _ = p.values[field.ID+docform.SignatureIDSuffix].(string)
			picture, err = docform.DecodeImage(url)
			return picture, number, err
		}
	}
	return nil, "", nil
}

// label is what the page of signatures calls the actor.
func (a actor) label() string {
	switch a.Kind {
	case string(authz.KindAPIKey):
		return "API key " + a.KeyID
	default:
		return cmp.Or(a.Name, a.Email)
	}
}
