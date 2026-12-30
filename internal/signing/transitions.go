package signing

import (
	"context"
	"errors"
	"slices"
	"time"

	"github.com/gofiber/fiber/v3"
	"github.com/jackc/pgx/v5"

	"github.com/shurco/gosign/pkg/utils/webutil"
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

// checkState gives an error if the state of the document is not one of the possible ones.
func checkState(status string, possible ...string) error {
	if slices.Contains(possible, status) {
		return nil
	}
	return documentErrors[status]
}

// checkTurn gives an error if the signer can do nothing with the document now.
func (d *Document) checkTurn(signer *Signer, now time.Time) error {
	if d.overdue(now) {
		return errExpired
	}
	if err := checkState(d.Status, DocumentSent); err != nil {
		return err
	}
	return signerErrors[signer.Status]
}

// change runs a change in a transaction. Do locks the document and returns it, also together with an
// error. If the deadline has passed, do returns errExpired before it writes anything. Then the
// document becomes expired, that is stored, and the caller still gets the error.
func (s *Service) change(ctx context.Context, do func(tx pgx.Tx) (*Document, error)) error {
	var refusal error
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		doc, err := do(tx)
		if errors.Is(err, errExpired) && doc.Status == DocumentSent {
			refusal = err
			return finish(ctx, tx, doc, EventDocumentExpired, entry{At: s.opts.Now(), Actor: actor{Kind: actorSystem}})
		}
		return err
	})
	if err != nil {
		return err
	}
	return refusal
}

// finish closes a document with one of the events that end it. The entry has the time, the actor
// and the meta of the change that closes it.
func finish(ctx context.Context, tx pgx.Tx, doc *Document, event string, e entry) error {
	doc.Status = effects[event].to
	if err := markFinished(ctx, tx, doc.ID, doc.Status, e.At); err != nil {
		return err
	}
	e.Type, e.SignerID, e.Data = event, "", nil
	_, err := appendEvent(ctx, tx, doc.OrganizationID, doc.ID, e)
	return err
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
		if _, err := appendEvent(ctx, tx, doc.OrganizationID, doc.ID, e); err != nil {
			return err
		}
	}
	return nil
}
