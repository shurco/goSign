package signing

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"time"

	"github.com/gofiber/fiber/v3"
	"github.com/jackc/pgx/v5"

	"github.com/shurco/firmisto/internal/docform"
	"github.com/shurco/firmisto/pkg/utils/webutil"
)

var errNameRequired = webutil.NewError(fiber.StatusUnprocessableEntity, webutil.CodeNameRequired, "Enter your name before you sign the document")

// CompleteInput is what a signer sends to sign.
type CompleteInput struct {
	Values  map[string]any // answers by field id
	Consent Consent
}

// Complete signs the document. Then it is the turn of the next signers, or the document is
// completed. The same answers a second time are a success and change nothing: the first answer of
// the server may have been lost.
func (s *Service) Complete(ctx context.Context, token string, in CompleteInput, m Meta) error {
	return s.change(ctx, func(tx pgx.Tx) (*Document, error) {
		doc, signer, err := readByToken(ctx, tx, token, "FOR UPDATE")
		if err != nil {
			return nil, err
		}
		if signer.Status == SignerSigned { // before the state of the document, which may be closed by now
			return doc, checkRepeat(ctx, tx, doc, signer, in.Values)
		}
		e := s.entryOf(signer, m)
		if err := doc.checkTurn(signer, e.At); err != nil {
			return doc, err
		}
		if signer.Name == "" { // the journal and the page of signatures would not say who has signed
			return doc, errNameRequired
		}
		consent, err := in.Consent.accept(e.At)
		if err != nil {
			return doc, err
		}
		answers, faults, err := checkAnswers(ctx, tx, doc, signer, in.Values, e.At)
		if err != nil {
			return doc, err
		}
		if len(faults) > 0 {
			return doc, fieldsInvalid("Some answers are missing or wrong", faults)
		}
		return doc, sign(ctx, tx, doc, signer, answers, consent, e)
	})
}

// checkRepeat gives an error if the answers are not the ones that were signed.
func checkRepeat(ctx context.Context, tx pgx.Tx, doc *Document, signer *Signer, values map[string]any) error {
	// A date of signing in the answers must be the first one, also after midnight.
	answers, faults, err := checkAnswers(ctx, tx, doc, signer, values, *signer.SignedAt)
	if err != nil {
		return err
	}
	hash := sha256.Sum256(answers)
	if len(faults) > 0 || !bytes.Equal(hash[:], signer.valuesHash) {
		return signerErrors[SignerSigned]
	}
	return nil
}

// checkAnswers returns the answers in the form in which they are stored, or what is wrong with them
// by field id.
func checkAnswers(ctx context.Context, tx pgx.Tx, doc *Document, signer *Signer, values map[string]any, at time.Time) (answers []byte, faults map[string]string, err error) {
	others, err := loadOthers(ctx, tx, doc.ID, signer.ID)
	if err != nil {
		return nil, nil, err
	}
	clean, faults := docform.Validate(*doc.Form, signer.RoleID, values, others, at)
	if len(faults) == 0 {
		faults, err = checkFiles(ctx, tx, doc, signer, clean) // before the room: the name is printed
	}
	if err == nil && len(faults) == 0 {
		faults, err = checkRoom(ctx, tx, doc, clean)
	}
	if err != nil || len(faults) > 0 {
		return nil, faults, err
	}
	answers, err = json.Marshal(clean) // sorts the keys, so the same answers have the same hash
	return answers, nil, err
}

// sign stores checked answers and gives the turn to the next signers.
func sign(ctx context.Context, tx pgx.Tx, doc *Document, signer *Signer, answers []byte, consent acceptedConsent, e entry) error {
	if err := open(ctx, tx, doc, signer, e); err != nil {
		return err
	}
	hash := sha256.Sum256(answers)
	if err := markSigned(ctx, tx, answers, hash[:], consent, e); err != nil {
		return err
	}
	signer.Status = SignerSigned
	e.Type, e.Data = EventSignerSigned, signedData{ValuesSHA256: hex.EncodeToString(hash[:]), Consent: consent}
	if err := doc.record(ctx, tx, e); err != nil {
		return err
	}
	if doc.currentGroup() == 0 {
		e.Data = nil
		return finish(ctx, tx, doc, EventDocumentCompleted, e)
	}
	return invite(ctx, tx, doc, e)
}
