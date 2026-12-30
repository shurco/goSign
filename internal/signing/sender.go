package signing

import (
	"context"
	"slices"
	"strings"
	"time"

	"github.com/gofiber/fiber/v3"
	"github.com/jackc/pgx/v5"

	"github.com/shurco/gosign/internal/authz"
	"github.com/shurco/gosign/internal/handlers/requires"
	"github.com/shurco/gosign/pkg/utils/webutil"
)

// remindPause is how long the sender waits before a signer gets the next email.
const remindPause = 5 * time.Minute

var (
	errTooSoon       = webutil.NewError(fiber.StatusTooManyRequests, webutil.CodeTooSoon, "The signer was invited or reminded less than 5 minutes ago")
	errSignerNoEmail = webutil.NewError(fiber.StatusConflict, webutil.CodeSignerNoEmail, "The signer gets no emails from us. Pass the link on yourself.")
)

// senderEntry is what the journal says about a member or an API key that does something now.
func (s *Service) senderEntry(ctx context.Context, tx pgx.Tx, p authz.Principal, m Meta) (entry, error) {
	who, err := loadActor(ctx, tx, p)
	return entry{At: s.opts.Now(), Actor: who, Meta: m}, err
}

// Void withdraws a document. The signers of a sent one have a right to know why.
func (s *Service) Void(ctx context.Context, p authz.Principal, docID, reason string, m Meta) error {
	reason, err := cleanReason(reason)
	if err != nil {
		return err
	}
	return s.change(ctx, func(tx pgx.Tx) (*Document, error) {
		doc, err := lockDocument(ctx, tx, p.OrgID, docID)
		if err != nil {
			return nil, err
		}
		e, err := s.senderEntry(ctx, tx, p, m)
		if err != nil {
			return doc, err
		}
		if err := doc.checkOpen(e.At, effects[EventDocumentVoided].from...); err != nil {
			return doc, err
		}
		if doc.Status == DocumentSent && reason == "" {
			return doc, fiber.NewError(fiber.StatusBadRequest, "Reason is required")
		}
		e.Data = reasonData{Reason: reason}
		return doc, finish(ctx, tx, doc, EventDocumentVoided, e)
	})
}

// Remind asks signers again to sign, with the same link. Without ids it asks everybody whose turn
// it is. If one of them cannot be asked now, nobody is.
func (s *Service) Remind(ctx context.Context, p authz.Principal, docID string, signerIDs []string, m Meta) error {
	if err := requires.Email(ctx); err != nil {
		return err
	}
	return s.change(ctx, func(tx pgx.Tx) (*Document, error) {
		doc, err := lockDocument(ctx, tx, p.OrgID, docID)
		if err != nil {
			return nil, err
		}
		e, err := s.senderEntry(ctx, tx, p, m)
		if err != nil {
			return doc, err
		}
		if err := doc.checkOpen(e.At, DocumentSent); err != nil {
			return doc, err
		}
		signers, err := doc.toRemind(signerIDs)
		if err != nil {
			return doc, err
		}
		e.Type = EventSignerReminded
		for _, signer := range signers {
			asked, err := askedAfter(ctx, tx, signer.ID, doc.ID, e.At.Add(-remindPause))
			if err != nil {
				return doc, err
			}
			if asked {
				return doc, errTooSoon
			}
			e.SignerID = signer.ID
			if _, err := appendEvent(ctx, tx, doc.OrganizationID, doc.ID, e); err != nil {
				return doc, err
			}
		}
		return doc, nil
	})
}

// toRemind finds the signers with these ids, or all whose turn it is. It gives an error if one of
// them cannot get a reminder.
func (d *Document) toRemind(ids []string) ([]*Signer, error) {
	if len(ids) == 0 {
		for _, signer := range d.Signers {
			if slices.Contains(inTurn, signer.Status) {
				ids = append(ids, signer.ID)
			}
		}
	}
	var signers []*Signer
	for _, id := range ids {
		i := slices.IndexFunc(d.Signers, func(signer Signer) bool { return strings.EqualFold(signer.ID, id) })
		if i < 0 {
			return nil, errNotFound
		}
		signer := &d.Signers[i]
		if err := checkSigner(signer, EventSignerReminded); err != nil {
			return nil, err
		}
		if signer.Delivery != deliveryEmail || signer.Email == "" {
			return nil, errSignerNoEmail
		}
		if !slices.Contains(signers, signer) { // the same id twice
			signers = append(signers, signer)
		}
	}
	return signers, nil
}

// UpdateSigner gives the place of a signer to another person, or corrects the address. The link of
// before dies and the answers so far are deleted: they belong to whoever had that link.
func (s *Service) UpdateSigner(ctx context.Context, p authz.Principal, signerID, name, email string, m Meta) error {
	typed, err := newContact(name, email)
	if err != nil {
		return err
	}
	return s.change(ctx, func(tx pgx.Tx) (*Document, error) {
		doc, signer, err := lockSigner(ctx, tx, p.OrgID, signerID)
		if err != nil {
			return nil, err
		}
		e, err := s.senderEntry(ctx, tx, p, m)
		if err != nil {
			return doc, err
		}
		if err := doc.checkOpen(e.At, DocumentSent); err != nil {
			return doc, err
		}
		if err := checkSigner(signer, EventSignerChanged); err != nil {
			return doc, err
		}

		if err := saveContact(ctx, tx, signer.ID, typed); err != nil {
			return doc, err
		}
		if err := saveDraft(ctx, tx, signer.ID, nil); err != nil {
			return doc, err
		}
		if _, err := setToken(ctx, tx, signer.ID, signer.tokenVersion+1); err != nil {
			return doc, err
		}
		e.Type, e.SignerID = EventSignerChanged, signer.ID
		e.Data = changedData{Old: contact{Name: signer.Name, Email: signer.Email}, New: typed}
		_, err = appendEvent(ctx, tx, doc.OrganizationID, doc.ID, e)
		return doc, err
	})
}
