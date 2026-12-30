package signing

import (
	"context"
	"slices"

	"github.com/gofiber/fiber/v3"
	"github.com/jackc/pgx/v5"

	"github.com/shurco/gosign/pkg/utils/webutil"
)

// documentErrors say why an action is not possible, by the state of the document.
var documentErrors = map[string]error{
	DocumentDraft:     webutil.NewError(fiber.StatusConflict, webutil.CodeNotSent, "The document is not sent yet"),
	DocumentSent:      webutil.NewError(fiber.StatusConflict, webutil.CodeAlreadySent, "The document is already sent"),
	DocumentCompleted: webutil.NewError(fiber.StatusConflict, webutil.CodeCompleted, "Everybody has already signed the document"),
	DocumentDeclined:  webutil.NewError(fiber.StatusConflict, webutil.CodeDeclined, "A signer has declined the document"),
	DocumentExpired:   webutil.NewError(fiber.StatusGone, webutil.CodeExpired, "The deadline of the document has passed"),
	DocumentVoided:    webutil.NewError(fiber.StatusGone, webutil.CodeVoided, "The sender has withdrawn the document"),
}

// checkState gives an error if the state of the document is not one of the possible ones.
func checkState(status string, possible ...string) error {
	if slices.Contains(possible, status) {
		return nil
	}
	return documentErrors[status]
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
