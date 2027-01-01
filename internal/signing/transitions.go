package signing

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/gofiber/fiber/v3"
	"github.com/jackc/pgx/v5"

	"github.com/shurco/firmisto/pkg/logging"
	"github.com/shurco/firmisto/pkg/utils/webutil"
)

var errExpired = webutil.NewError(fiber.StatusGone, webutil.CodeExpired, "The deadline of the document has passed")

// documentErrors say why an action is not possible, by the state of the document.
var documentErrors = map[string]error{
	DocumentDraft:     webutil.NewError(fiber.StatusConflict, webutil.CodeNotSent, "The document is not sent yet"),
	DocumentSent:      webutil.NewError(fiber.StatusConflict, webutil.CodeAlreadySent, "The document is already sent"),
	DocumentCompleted: webutil.NewError(fiber.StatusConflict, webutil.CodeCompleted, "Everybody has already signed the document"),
	DocumentDeclined:  webutil.NewError(fiber.StatusConflict, webutil.CodeDeclined, "A signer has declined the document"),
	DocumentExpired:   errExpired,
	DocumentVoided:    webutil.NewError(fiber.StatusGone, webutil.CodeVoided, "The sender has withdrawn the document"),
}

// signerErrors say why it is not the turn of a signer, by the state of the signer.
var signerErrors = map[string]error{
	SignerWaiting:  webutil.NewError(fiber.StatusConflict, webutil.CodeNotYourTurn, "It is not your turn yet: other people sign the document first"),
	SignerSigned:   webutil.NewError(fiber.StatusConflict, webutil.CodeAlreadySigned, "You have already signed the document"),
	SignerDeclined: documentErrors[DocumentDeclined],
}

// senderErrors are signerErrors for the sender, who wants to do something with the signer.
var senderErrors = map[string]error{
	SignerWaiting:  webutil.NewError(fiber.StatusConflict, webutil.CodeNotYourTurn, "It is not the turn of the signer yet"),
	SignerSigned:   webutil.NewError(fiber.StatusConflict, webutil.CodeAlreadySigned, "The signer has already signed the document"),
	SignerDeclined: documentErrors[DocumentDeclined],
}

// checkState gives an error if the state of the document is not one of the possible ones.
func checkState(status string, possible ...string) error {
	if slices.Contains(possible, status) {
		return nil
	}
	if err, known := documentErrors[status]; known {
		return err
	}
	return fmt.Errorf("signing: unknown state %q of a document", status)
}

// checkOpen is checkState that also looks at the deadline.
func (d *Document) checkOpen(now time.Time, possible ...string) error {
	if d.overdue(now) {
		return errExpired
	}
	return checkState(d.Status, possible...)
}

// checkTurn gives an error if the signer can do nothing with the document now.
func (d *Document) checkTurn(signer *Signer, now time.Time) error {
	if err := d.checkOpen(now, DocumentSent); err != nil {
		return err
	}
	return signerErrors[signer.Status]
}

// checkSigner gives an error if the state of the signer does not allow the event of the sender.
func checkSigner(signer *Signer, event string) error {
	if slices.Contains(effects[event].signerFrom, signer.Status) {
		return nil
	}
	return senderErrors[signer.Status]
}

// change runs a change in a transaction. Do locks the document and returns it, also together with an
// error. If the deadline has passed, do returns errExpired before it writes anything. Then the
// document becomes expired, that is stored, and the caller still gets the error.
func (s *Service) change(ctx context.Context, do func(tx pgx.Tx) (*Document, error)) error {
	can := readChannels(ctx) // before the transaction, which holds a connection already
	var refusal error
	var doc *Document
	var skipped int
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) (err error) {
		doc, err = do(tx)
		if errors.Is(err, errExpired) && doc.Status == DocumentSent {
			refusal = err
			err = finish(ctx, tx, doc, EventDocumentExpired, entry{At: s.opts.Now(), Actor: actor{Kind: actorSystem}})
		}
		if err != nil {
			return err
		}
		skipped, err = announce(ctx, tx, doc, can)
		return err
	})
	if err != nil {
		return err
	}
	if skipped > 0 {
		logging.Log.Warn().Str("document_id", doc.ID).Str("status", doc.Status).Int("people", skipped).
			Msg("The document is closed, but people get no message: email or SMS is not configured")
	}
	return refusal
}

// finish closes a document with one of the events that end it, and lets the worker make the file of a
// completed one. The entry has everything but the type of the event.
func finish(ctx context.Context, tx pgx.Tx, doc *Document, event string, e entry) error {
	doc.Status = effects[event].to
	if err := markFinished(ctx, tx, doc.ID, doc.Status, e.At); err != nil {
		return err
	}
	e.Type, e.SignerID = event, ""
	if event == EventDocumentCompleted {
		brand, err := freezeBrand(ctx, tx, doc.OrganizationID)
		if err != nil {
			return err
		}
		e.Data = completedData{Brand: brand}
	}
	if err := doc.record(ctx, tx, e); err != nil {
		return err
	}
	if event != EventDocumentCompleted {
		return nil
	}
	return enqueueSeal(ctx, tx, doc.ID)
}

// invite gives the turn to the signers of the current group who still wait. The entry has the
// time, the actor and the meta of the change that brought the turn.
func invite(ctx context.Context, tx pgx.Tx, doc *Document, e entry) error {
	group := doc.currentGroup()
	e.Type, e.Data = EventSignerInvited, nil
	for i := range doc.Signers {
		signer := &doc.Signers[i]
		if signer.Position != group || signer.Status != SignerWaiting {
			continue
		}
		if err := markInvited(ctx, tx, signer.ID, e.At); err != nil {
			return err
		}
		signer.Status = SignerInvited
		e.SignerID = signer.ID
		if err := doc.record(ctx, tx, e); err != nil {
			return err
		}
	}
	return nil
}
