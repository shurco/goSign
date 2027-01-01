package signing

import (
	"context"
	"time"

	"github.com/shurco/firmisto/internal/docform"
	"github.com/shurco/firmisto/internal/files"
	"github.com/shurco/firmisto/internal/mail"
	"github.com/shurco/firmisto/internal/queries"
)

// Receipt is what a signer learns after they have signed.
type Receipt struct {
	SignedAt     time.Time `json:"signed_at"`
	SignatureIDs []string  `json:"signature_ids"` // the numbers of the signatures, in the order of the fields
	NextSigner   string    `json:"next_signer"`   // whose turn it is now; empty if nobody's, or the name is unknown
	Completed    bool      `json:"completed"`
	Mailed       bool      `json:"mailed"` // the signer gets the finished document by email
}

// Receipt reads what the signer with the token has signed. It is for right after Complete.
func (s *Service) Receipt(ctx context.Context, token string) (*Receipt, error) {
	doc, signer, err := readByToken(ctx, s.pool, token, "")
	if err != nil {
		return nil, err
	}
	if signer.SignedAt == nil { // the sender has given the place to another person just now
		return nil, errNotFound
	}
	values, err := loadDraft(ctx, s.pool, signer.ID) // the column has the answers after signing too
	if err != nil {
		return nil, err
	}
	receipt := &Receipt{SignedAt: *signer.SignedAt, SignatureIDs: []string{}, Completed: doc.Status == DocumentCompleted}
	// announce queues the email also when nobody knows whether it can be sent, the page promises it only
	// when somebody does: "keep this link" is true either way.
	ready, _ := mail.Ready(ctx)
	receipt.Mailed = signer.Email != "" && ready
	for _, field := range doc.Form.Fields {
		if number, ok := values[field.ID+docform.SignatureIDSuffix].(string); ok && field.RoleID == signer.RoleID {
			receipt.SignatureIDs = append(receipt.SignatureIDs, number)
		}
	}
	if doc.Status != DocumentSent {
		return receipt, nil
	}
	group := doc.currentGroup()
	for _, other := range doc.Signers {
		if other.Position == group && other.Status != SignerSigned {
			receipt.NextSigner = other.Name
			break
		}
	}
	return receipt, nil
}

// SignedWith is what a signer has signed with, for the members of the organization.
type SignedWith struct {
	Method string // of the first signature that says it, see docform.MethodSuffix
	Files  []AttachedFile
}

// SignedWith returns that of the signers of the document who have signed, by their id.
func (s *Service) SignedWith(ctx context.Context, doc *Document) (map[string]SignedWith, error) {
	attached, err := queries.NewFileQueries(s.pool).DocumentAttachments(ctx, doc.OrganizationID, doc.ID)
	if err != nil {
		return nil, err
	}
	signed := map[string]SignedWith{}
	for _, signer := range doc.Signers {
		if signer.Status != SignerSigned {
			continue
		}
		values, err := loadDraft(ctx, s.pool, signer.ID)
		if err != nil {
			return nil, err
		}
		signed[signer.ID] = SignedWith{Method: methodOf(*doc.Form, signer.RoleID, values), Files: filesOf(attached, signer.ID)}
	}
	return signed, nil
}

func methodOf(form docform.Form, roleID string, values map[string]any) string {
	for _, field := range form.Fields {
		if method, ok := values[field.ID+docform.MethodSuffix].(string); ok && field.RoleID == roleID {
			return method
		}
	}
	return ""
}

func filesOf(attached []files.File, signerID string) (own []AttachedFile) {
	for _, f := range attached {
		if f.SignerID == signerID {
			own = append(own, Attached(f))
		}
	}
	return own
}
