package signing

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/shurco/firmisto/internal/docform"
	"github.com/shurco/firmisto/internal/queries"
	"github.com/shurco/firmisto/pkg/pdf/engine"
)

// View is what a signer may see. How much is filled depends on the signer:
//   - before their turn: DocumentID, Status, Title, Sender and Signer.Status;
//   - after they have signed or the document was closed: also their name, and when they signed or
//     declined. The link is on paper copies of old documents, so any reader can come here;
//   - in their turn: everything.
type View struct {
	DocumentID string
	// OrganizationID owns the document, its brand and the pages of the form. It is not for the signer.
	OrganizationID string
	Status         string // of the document. It is expired from the deadline on, also before that is stored
	Title          string
	Sender         string // the name of the organization
	SenderName     string // of the person who has sent the document, empty for an API key
	Signer         Signer
	Finished       Finished `json:"-"` // for the download

	Message   string
	Locale    string
	ExpiresAt *time.Time
	Timezone  string
	Signers   []Signer               // all of them, in the order of signing
	Pages     map[string]engine.Size // of the pages of the form, by their id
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
		DocumentID: doc.ID, OrganizationID: doc.OrganizationID, Status: doc.Status, Title: doc.Title, Sender: sender.Name,
		Signer: Signer{Status: signer.Status}, Finished: doc.Finished(),
	}
	// From the journal, like everything that says who has done what.
	err = s.pool.QueryRow(ctx, `SELECT body -> 'actor' ->> 'name' FROM document_event WHERE document_id = $1 AND type = $2`,
		doc.ID, EventDocumentSent).Scan(&view.SenderName)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return nil, err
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
	view.Message, view.Locale, view.ExpiresAt = doc.Message, doc.Locale, doc.ExpiresAt
	view.Form, view.Consent = doc.Form, &consents[0]
	view.Timezone, view.Signers = doc.Form.Timezone, doc.Signers
	pages, err := s.opts.Pages(ctx, doc.OrganizationID, pageFiles(*doc.Form))
	if err != nil {
		return nil, err
	}
	view.Pages = pageSizes(*doc.Form, pages)
	if view.Answers, err = loadOthers(ctx, s.pool, doc.ID, signer.ID); err != nil {
		return nil, err
	}
	if view.Draft, err = loadDraft(ctx, s.pool, signer.ID); err != nil {
		return nil, err
	}
	return view, nil
}

// Unsigned is what the download of a document before signing needs.
type Unsigned struct {
	OrganizationID, Title string
	Form                  docform.Form
	Values                map[string]any // of the sender, see docform.Fixed
}

// Unsigned reads the document for the signer with this token. Only in their turn, when View has the pages.
func (s *Service) Unsigned(ctx context.Context, token string) (*Unsigned, error) {
	doc, signer, err := readByToken(ctx, s.pool, token, "")
	if err != nil {
		return nil, err
	}
	if err := doc.checkTurn(signer, s.opts.Now()); err != nil {
		return nil, err
	}
	others, err := loadOthers(ctx, s.pool, doc.ID, signer.ID)
	if err != nil {
		return nil, err
	}
	draft, err := loadDraft(ctx, s.pool, signer.ID)
	if err != nil {
		return nil, err
	}
	return &Unsigned{
		OrganizationID: doc.OrganizationID, Title: doc.Title, Form: *doc.Form,
		Values: docform.Fixed(*doc.Form, signer.RoleID, draft, others, s.opts.Now()),
	}, nil
}
