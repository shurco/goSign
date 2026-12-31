package signing

import (
	"context"
	"time"

	"github.com/shurco/gosign/internal/docform"
	"github.com/shurco/gosign/internal/queries"
)

// View is what a signer may see. How much is filled depends on the signer:
//   - before their turn: DocumentID, Status, Title, Sender and Signer.Status;
//   - after they have signed or the document was closed: also their name, and when they signed or
//     declined. The link is on paper copies of old documents, so any reader can come here;
//   - in their turn: everything.
type View struct {
	DocumentID string
	// OrganizationID owns the pages of the form. It is filled with the form and is not for the signer.
	OrganizationID string
	Status         string // of the document. It is expired from the deadline on, also before that is stored
	Title          string
	Sender         string // the name of the organization
	Signer         Signer
	Finished       Finished `json:"-"` // for the download

	Message   string
	Locale    string
	ExpiresAt *time.Time
	Form      *docform.Form
	Answers   map[string]any // of all who have signed
	Draft     map[string]any // of this signer
	Consent   *ConsentTexts
}

// View reads the document for the signer with this token. It changes nothing: mail scanners follow
// links too.
func (s *Service) View(ctx context.Context, token string) (*View, error) {
	doc, signer, err := readByToken(ctx, s.pool, token, "")
	if err != nil {
		return nil, err
	}
	sender, err := (&queries.OrganizationQueries{Pool: s.pool}).GetSender(ctx, doc.OrganizationID)
	if err != nil {
		return nil, err
	}

	now := s.opts.Now()
	view := &View{
		DocumentID: doc.ID, Status: doc.Status, Title: doc.Title, Sender: sender.Name,
		Signer: Signer{Status: signer.Status}, Finished: doc.Finished(),
	}
	if doc.overdue(now) {
		view.Status = DocumentExpired
	}
	if signer.Status == SignerWaiting {
		return view, nil
	}
	if canAct := doc.checkTurn(signer, now) == nil; !canAct {
		view.Signer = Signer{Name: signer.Name, Status: signer.Status, SignedAt: signer.SignedAt, DeclinedAt: signer.DeclinedAt}
		return view, nil
	}

	view.Signer = *signer
	view.OrganizationID = doc.OrganizationID
	view.Message, view.Locale, view.ExpiresAt = doc.Message, doc.Locale, doc.ExpiresAt
	view.Form, view.Consent = doc.Form, &consents[0]
	if view.Answers, err = loadOthers(ctx, s.pool, doc.ID, signer.ID); err != nil {
		return nil, err
	}
	if view.Draft, err = loadDraft(ctx, s.pool, signer.ID); err != nil {
		return nil, err
	}
	return view, nil
}
