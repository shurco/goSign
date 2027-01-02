package signing

// Automatic reminders. Each one is a job that is planned when a signer is invited or the terms of a
// sent document change. The job looks at the document when it runs: a reminder that nobody needs any
// more does nothing, so a job is never taken back.

import (
	"context"
	"errors"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/shurco/firmisto/internal/jobs"
	"github.com/shurco/firmisto/internal/mail"
)

const (
	day = 24 * time.Hour

	// autoRemindPause is the least time between two emails to a signer before an automatic reminder. A
	// reminder by hand counts too.
	autoRemindPause = day
)

// scheduleReminders plans those of one invitation that are later than after.
func scheduleReminders(ctx context.Context, tx pgx.Tx, doc *Document, signerID string, invitedAt, after time.Time) error {
	if len(doc.ReminderDays) == 0 {
		return nil
	}
	plan := func(at time.Time, p jobs.SignerRemind) error {
		if !at.After(after) {
			return nil
		}
		p.DocumentID, p.SignerID, p.InvitedAt = doc.ID, signerID, invitedAt
		return jobs.Enqueue(ctx, tx, jobs.KindSignerRemind, p, at)
	}
	for _, days := range doc.ReminderDays {
		if err := plan(invitedAt.Add(time.Duration(days)*day), jobs.SignerRemind{Days: days}); err != nil {
			return err
		}
	}
	if doc.ExpiresAt == nil {
		return nil
	}
	return plan(doc.ExpiresAt.Add(-day), jobs.SignerRemind{Deadline: *doc.ExpiresAt})
}

// wants tells whether the planned reminder still fits the document: it is the turn of the signer, before
// the deadline, with the same invitation, and a day that is still set or the deadline that the reminder
// was planned for. An overdue document belongs to the job of the deadline.
func (d *Document) wants(p jobs.SignerRemind, signer *Signer, now time.Time) bool {
	if d.Status != DocumentSent || d.late(now) || !slices.Contains(inTurn, signer.Status) || !signer.getsEmails() ||
		signer.InvitedAt == nil || !signer.InvitedAt.Equal(p.InvitedAt) {
		return false
	}
	if p.Days > 0 {
		return slices.Contains(d.ReminderDays, p.Days)
	}
	return len(d.ReminderDays) > 0 && d.ExpiresAt != nil && d.ExpiresAt.Equal(p.Deadline)
}

// AutoRemind is the job of a planned reminder: Remind without a person who asks. It does nothing if
// the turn of the signer is over, the deadline has moved or the signer got an email less than a day ago.
func (s *Service) AutoRemind(ctx context.Context, p jobs.SignerRemind) error {
	notReady := mail.Require(ctx) // before the transaction, which holds a connection already
	err := s.change(ctx, func(tx pgx.Tx) (*Document, error) {
		doc, err := lockForJob(ctx, tx, p.DocumentID)
		if err != nil {
			return nil, err
		}
		now := s.opts.Now()
		signer := doc.signer(p.SignerID)
		if signer == nil || !doc.wants(p, signer, now) {
			return doc, nil
		}
		var archived bool
		if err := tx.QueryRow(ctx, `SELECT archived_at IS NOT NULL FROM organization WHERE id = $1`, doc.OrganizationID).Scan(&archived); err != nil || archived {
			return doc, err
		}
		asked, err := askedAfter(ctx, tx, signer.ID, doc.ID, now.Add(-autoRemindPause))
		if err != nil || asked {
			return doc, err
		}
		if notReady != nil {
			return doc, notReady // the job runs again
		}
		return doc, doc.record(ctx, tx, entry{Type: EventSignerReminded, SignerID: signer.ID, At: now, Actor: actor{Kind: actorSystem}})
	})
	if errors.Is(err, errNotFound) {
		return nil
	}
	return err
}
