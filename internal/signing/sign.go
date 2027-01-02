package signing

import (
	"context"
	"strings"
	"unicode"

	"github.com/gofiber/fiber/v3"
	"github.com/jackc/pgx/v5"

	"github.com/shurco/firmisto/internal/docform"
	"github.com/shurco/firmisto/pkg/utils/webutil"
)

var errAlreadyIdentified = webutil.NewError(fiber.StatusConflict, webutil.CodeAlreadyIdentified, "Only the sender can change your name and email address now")

// act is change for a signer whose turn it is. The entry has everything but the type and the data
// of the event.
func (s *Service) act(ctx context.Context, token string, m Meta, do func(tx pgx.Tx, doc *Document, signer *Signer, e entry) error) error {
	return s.change(ctx, func(tx pgx.Tx) (*Document, error) {
		doc, signer, err := readByToken(ctx, tx, token, "FOR UPDATE")
		if err != nil {
			return nil, err
		}
		e := s.entryOf(signer, m)
		if err := doc.checkTurn(signer, e.At); err != nil {
			return doc, err
		}
		return doc, do(tx, doc, signer, e)
	})
}

// entryOf is what the journal says about a signer who does something now.
func (s *Service) entryOf(signer *Signer, m Meta) entry {
	return entry{
		SignerID: signer.ID, At: s.opts.Now(), Meta: m,
		Actor: actor{Kind: actorSigner, ID: signer.ID, Name: signer.Name, Email: signer.Email},
	}
}

// Open keeps that the signer has seen the document. The second time it changes nothing.
func (s *Service) Open(ctx context.Context, token string, m Meta) error {
	return s.act(ctx, token, m, func(tx pgx.Tx, doc *Document, signer *Signer, e entry) error {
		return open(ctx, tx, doc, signer, e)
	})
}

func open(ctx context.Context, tx pgx.Tx, doc *Document, signer *Signer, e entry) error {
	if signer.Status != SignerInvited {
		return nil
	}
	if err := markOpened(ctx, tx, e); err != nil {
		return err
	}
	signer.Status = SignerOpened
	e.Type = EventSignerOpened
	return doc.record(ctx, tx, e)
}

// Identify stores the name and the email address that the signer has typed. It replaces both as
// long as one of them is empty: a sender who does not know the person leaves the name of the role.
func (s *Service) Identify(ctx context.Context, token, name, email string, m Meta) error {
	can := readChannels(ctx) // before the transaction
	return s.act(ctx, token, m, func(tx pgx.Tx, doc *Document, signer *Signer, e entry) error {
		typed, err := newContact(name, email)
		if err != nil {
			return err
		}
		stored := contact{Name: signer.Name, Email: signer.Email}
		if typed == stored { // the answer to the first request was lost
			return nil
		}
		if stored.Name != "" && stored.Email != "" {
			return errAlreadyIdentified
		}

		if err := saveContact(ctx, tx, signer.ID, typed, can.mail); err != nil {
			return err
		}
		e.Type, e.Data = EventSignerChanged, changedData{Old: stored, New: typed}
		return doc.record(ctx, tx, e)
	})
}

// newContact checks a name and an email address that somebody has typed.
func newContact(name, email string) (contact, error) {
	typed := contact{Name: strings.TrimSpace(name), Email: strings.TrimSpace(email)}
	if err := webutil.ValidateStruct(typed); err != nil {
		return contact{}, fiber.NewError(fiber.StatusBadRequest, err.Error())
	}
	if strings.ContainsFunc(typed.Name, unicode.IsControl) {
		return contact{}, fiber.NewError(fiber.StatusBadRequest, "The name has a character that cannot be stored")
	}
	return typed, nil
}

// SaveDraft keeps the answers so far as they are. It checks only their size, the journal says
// nothing about it, and it does not open the document.
func (s *Service) SaveDraft(ctx context.Context, token string, values map[string]any) error {
	tooLarge := docform.TooLarge(values) // before the document is locked: megabytes take their time
	return s.act(ctx, token, Meta{}, func(tx pgx.Tx, _ *Document, signer *Signer, _ entry) error {
		if tooLarge {
			return fieldsInvalid("The answers are too large", map[string]string{docform.AllFields: "The answers are larger than 5 MB"})
		}
		return saveDraft(ctx, tx, signer.ID, values)
	})
}

// Decline refuses to sign. That closes the document for everybody.
func (s *Service) Decline(ctx context.Context, token, reason string, m Meta) error {
	return s.act(ctx, token, m, func(tx pgx.Tx, doc *Document, signer *Signer, e entry) error {
		reason, err := cleanReason(reason)
		if err != nil {
			return err
		}
		if err := markDeclined(ctx, tx, reason, e); err != nil {
			return err
		}
		signer.Status = SignerDeclined
		e.Type, e.Data = EventSignerDeclined, reasonData{Reason: reason}
		if err := doc.record(ctx, tx, e); err != nil {
			return err
		}
		return finish(ctx, tx, doc, EventDocumentDeclined, e)
	})
}
