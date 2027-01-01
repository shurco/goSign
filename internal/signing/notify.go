package signing

import (
	"cmp"
	"context"
	"errors"
	"slices"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/shurco/firmisto/internal/jobs"
	"github.com/shurco/firmisto/internal/mail"
	"github.com/shurco/firmisto/internal/sms"
	"github.com/shurco/firmisto/pkg/logging"
)

// letter is a message about a document that somebody has to get now.
type letter struct {
	orgID  string
	locale string
	to     string // an address, or a phone number for an SMS
	data   map[string]any
	// replyTo is the address of the person who has sent the document, for the emails to signers.
	replyTo string
}

// Notify sends the message of a job. If nobody needs it any more, it does nothing. The same id for
// every attempt lets a mailbox recognize an email that comes twice.
func (s *Service) Notify(ctx context.Context, jobID string, p jobs.SigningNotify) error {
	var l *letter
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		doc, err := lockForJob(ctx, tx, p.DocumentID)
		if err != nil {
			return err
		}
		if p.SignerID == "" {
			l, err = s.authorLetter(ctx, tx, doc, p.Template)
		} else {
			l, err = s.signerLetter(ctx, tx, doc, p)
		}
		return err
	})
	if errors.Is(err, errNotFound) || err == nil && l == nil {
		return nil
	}
	if err != nil {
		return err
	}

	if p.Template == templateSMS {
		link, _ := l.data["SigningLink"].(string)
		return sms.Send(ctx, l.to, "Your document is completed. Download: "+link)
	}
	vars := mail.Vars{ID: jobID, OrgID: l.orgID, Data: l.data, ReplyTo: l.replyTo, Files: s.opts.Files}
	if err := mail.Send(ctx, p.Template, l.locale, l.to, vars); err != nil {
		return err
	}
	if asksToSign(p.Template) {
		// The mail server has the email, so an error must not send it again.
		if err := s.notified(context.WithoutCancel(ctx), p, l.to); err != nil {
			logging.Log.Error().Err(err).Str("signer_id", p.SignerID).Msg("The email was sent, but its event is not stored")
		}
	}
	return nil
}

func asksToSign(template string) bool {
	return template == templateInvitation || template == templateReminder
}

// signerLetter asks for a signature only while the signer can give it. The finished document goes to
// everybody, also after the organization was archived. The result is nil if there is nothing to send.
func (s *Service) signerLetter(ctx context.Context, tx pgx.Tx, doc *Document, p jobs.SigningNotify) (*letter, error) {
	signer := doc.signer(p.SignerID)
	if signer == nil {
		return nil, errNotFound
	}
	to := signer.Email
	if p.Template == templateSMS {
		to = signer.Phone
	}
	if to == "" {
		return nil, nil
	}
	if asksToSign(p.Template) {
		var archived bool
		err := tx.QueryRow(ctx, `SELECT archived_at IS NOT NULL FROM organization WHERE id = $1`, doc.OrganizationID).Scan(&archived)
		if err != nil || archived || doc.checkTurn(signer, s.opts.Now()) != nil {
			return nil, err
		}
		if outdated, err := isOutdated(ctx, tx, p); err != nil || outdated {
			return nil, err
		}
	}
	token, err := currentToken(ctx, tx, signer)
	if err != nil {
		return nil, err
	}
	l := doc.letter(to, signer.Name)
	l.data["SigningLink"] = s.link(token)
	// Who has left the organization gets no answers about its documents.
	_, l.replyTo, err = author(ctx, tx, doc)
	if errors.Is(err, pgx.ErrNoRows) {
		err = nil
	}
	return l, err
}

// author is the name and the address of the person who has made the document, pgx.ErrNoRows for an
// API key and for a person who is not in the organization any more.
func author(ctx context.Context, tx pgx.Tx, doc *Document) (name, email string, err error) {
	err = tx.QueryRow(ctx, `
		SELECT concat_ws(' ', u.first_name, u.last_name), u.email
		FROM "user" u JOIN organization_member m ON m.user_id = u.id AND m.organization_id = $2
		WHERE u.id = NULLIF($1, '')::uuid AND u.archived_at IS NULL
	`, doc.CreatedBy, doc.OrganizationID).Scan(&name, &email)
	return name, email, err
}

// authorLetter has no link that opens the document by itself: the finished file is behind the sign-in,
// on the page of the document. It is nil if nobody has
// to be told: an API key has no email address, who has left the organization must not hear about its
// documents, and an author who has signed too gets the email of a signer.
func (s *Service) authorLetter(ctx context.Context, tx pgx.Tx, doc *Document, template string) (*letter, error) {
	name, email, err := author(ctx, tx, doc)
	if err != nil {
		return nil, notFound(err)
	}
	signs := slices.ContainsFunc(doc.Signers, func(signer Signer) bool { return strings.EqualFold(signer.Email, email) })
	if template == templateCompleted && signs {
		return nil, nil
	}
	l := doc.letter(email, name)
	if template == templateCompleted {
		l.data["SigningLink"] = s.opts.AppURL + "/documents/" + doc.ID // the name of the templates for "the link"
	}
	for _, signer := range doc.Signers {
		if signer.Status == SignerDeclined {
			l.data["SignerName"], l.data["Reason"] = cmp.Or(signer.Name, signer.Email), signer.DeclineReason
		}
	}
	return l, nil
}

// letter has what all messages about the document say.
func (d *Document) letter(to, name string) *letter {
	data := map[string]any{"RecipientName": name, "DocumentName": d.Title, "CustomMessage": d.Message}
	if d.ExpiresAt != nil {
		data["ExpiresAt"] = d.ExpiresAt.UTC().Format("2006-01-02 15:04 MST")
	}
	return &letter{orgID: d.OrganizationID, locale: d.Locale, to: to, data: data}
}

// notified keeps that the mail server took an email.
func (s *Service) notified(ctx context.Context, p jobs.SigningNotify, email string) error {
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		doc, err := lockForJob(ctx, tx, p.DocumentID)
		if err != nil {
			return err
		}
		return doc.record(ctx, tx, entry{
			Type: EventSignerNotified, SignerID: p.SignerID, At: s.opts.Now(), Actor: actor{Kind: actorSystem},
			Data: notifiedData{Template: p.Template, Email: email},
		})
	})
}
