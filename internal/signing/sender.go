package signing

import (
	"cmp"
	"context"
	"slices"
	"strings"
	"time"
	"unicode"

	"github.com/gofiber/fiber/v3"
	"github.com/jackc/pgx/v5"

	"github.com/shurco/gosign/internal/authz"
	"github.com/shurco/gosign/internal/files"
	"github.com/shurco/gosign/internal/mail"
	"github.com/shurco/gosign/internal/queries"
	"github.com/shurco/gosign/pkg/utils/webutil"
)

// maxPhone is the longest phone number in bytes that a correction takes.
const maxPhone = 64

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

// Void withdraws a document. A sent one needs a reason: people have already seen it.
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
// it is and who gets emails. If one of them cannot be asked now, nobody is.
func (s *Service) Remind(ctx context.Context, p authz.Principal, docID string, signerIDs []string, m Meta) error {
	// Read before the transaction, which holds a connection already. The faults of the request come first.
	notReady := mail.Require(ctx)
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
		if err := cmp.Or(err, notReady); err != nil {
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
			if err := doc.record(ctx, tx, e); err != nil {
				return doc, err
			}
		}
		return doc, nil
	})
}

// toRemind finds the signers with these ids, or all who can get a reminder. It gives an error if one
// of the ids cannot, or if nobody can.
func (d *Document) toRemind(ids []string) ([]*Signer, error) {
	if len(ids) == 0 {
		for _, signer := range d.Signers {
			if slices.Contains(inTurn, signer.Status) && signer.getsEmails() {
				ids = append(ids, signer.ID)
			}
		}
		if len(ids) == 0 {
			return nil, errSignerNoEmail
		}
	}
	var signers []*Signer
	for _, id := range ids {
		signer := d.signer(id)
		if signer == nil {
			return nil, errNotFound
		}
		if err := checkSigner(signer, EventSignerReminded); err != nil {
			return nil, err
		}
		if !signer.getsEmails() {
			return nil, errSignerNoEmail
		}
		if !slices.Contains(signers, signer) { // the same id twice
			signers = append(signers, signer)
		}
	}
	return signers, nil
}

// UpdateSigner gives the place of a signer to another person, or corrects the address. The link of
// before dies and the answers so far are deleted: they belong to whoever had that link. For the same
// reason a signer whose turn it is starts again with a new invitation. The old phone number goes too, else
// the person before gets the SMS with the new link: it stays only for the same name and address. The
// journal does not keep numbers.
func (s *Service) UpdateSigner(ctx context.Context, p authz.Principal, signerID, name, email, phone string, m Meta) error {
	typed, err := newContact(name, email)
	if err != nil {
		return err
	}
	if phone = strings.TrimSpace(phone); len(phone) > maxPhone || strings.ContainsFunc(phone, unicode.IsControl) {
		return fiber.NewError(fiber.StatusBadRequest, "The phone number cannot be stored")
	}
	var gone []files.File // the person before has attached them
	err = s.change(ctx, func(tx pgx.Tx) (*Document, error) {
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

		if err := replaceSigner(ctx, tx, signer.ID, typed, phone); err != nil {
			return doc, err
		}
		if gone, err = queries.NewFileQueries(tx).DeleteAttachments(ctx, doc.OrganizationID, signer.ID); err != nil {
			return doc, err
		}
		if _, err := setToken(ctx, tx, signer.ID, signer.tokenVersion+1); err != nil {
			return doc, err
		}
		e.Type, e.SignerID = EventSignerChanged, signer.ID
		e.Data = changedData{Old: contact{Name: signer.Name, Email: signer.Email}, New: typed}
		if err := doc.record(ctx, tx, e); err != nil {
			return doc, err
		}
		if slices.Contains(inTurn, signer.Status) {
			signer.Status = SignerWaiting // so that invite takes this signer, and nobody else
		}
		return doc, invite(ctx, tx, doc, e)
	})
	if err == nil {
		s.discard(ctx, gone)
	}
	return err
}
