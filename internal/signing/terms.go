package signing

import (
	"context"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/gofiber/fiber/v3"

	"github.com/shurco/firmisto/internal/authz"
	"github.com/shurco/firmisto/internal/jobs"
	"github.com/shurco/firmisto/pkg/utils/webutil"
)

// Terms are what can still change in a document that was sent. Both are the new values, also the ones
// that stay.
type Terms struct {
	ExpiresAt    *time.Time `json:"expires_at"`    // nil for no deadline
	ReminderDays []int      `json:"reminder_days"` // empty for no reminders
	ExternalID   string     `json:"external_id" validate:"max=255"`
	Metadata     Metadata   `json:"metadata"`
}

// Metadata is what a program keeps with its document. Read from JSON over an old one, it takes its
// place and is not mixed with it, and null clears it.
type Metadata map[string]any

// UnmarshalJSONFrom replaces the map. Without it a new object would be merged into the old one.
func (m *Metadata) UnmarshalJSONFrom(decoder *jsontext.Decoder) error {
	var next map[string]any
	if err := json.UnmarshalDecode(decoder, &next); err != nil {
		return err
	}
	*m = next
	return nil
}

// DraftOnly refuses what only a draft can take, with the reason for the state of the document.
func (d *Document) DraftOnly() error { return checkState(d.Status, DocumentDraft) }

// UpdateSent moves the deadline and changes the reminders and the data of the program of a sent document. The signatures that are
// there stay. Before is the document that the terms were made from: if somebody has changed it since
// then, that change is not lost, and the error is errDraftChanged. A new deadline gets a job of its
// own, and the one of the old deadline then does nothing.
func (s *Service) UpdateSent(ctx context.Context, p authz.Principal, before *Document, terms Terms, m Meta) (*Document, error) {
	if err := webutil.ValidateStruct(terms); err != nil {
		return nil, fiber.NewError(fiber.StatusBadRequest, err.Error())
	}
	if err := checkMetadata(terms.Metadata); err != nil {
		return nil, err
	}
	days, err := checkReminderDays(terms.ReminderDays)
	if err != nil {
		return nil, err
	}
	var updated *Document
	err = s.change(ctx, func(tx pgx.Tx) (*Document, error) {
		doc, err := lockDocument(ctx, tx, p.OrgID, before.ID)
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
		if !doc.UpdatedAt.Equal(before.UpdatedAt) {
			return doc, errDraftChanged
		}

		old := doc.ExpiresAt
		moved := !sameMoment(old, terms.ExpiresAt)
		replan := moved || !slices.Equal(doc.ReminderDays, days)
		doc.ExpiresAt, doc.ReminderDays = terms.ExpiresAt, days
		doc.ExternalID, doc.Metadata = terms.ExternalID, terms.Metadata
		if moved && doc.late(e.At) {
			return doc, fieldsInvalid("The deadline is wrong", map[string]string{"expires_at": msgLate})
		}
		if err := updateTerms(ctx, tx, doc); err != nil {
			return doc, err
		}
		if updated, err = loadDocument(ctx, tx, p.OrgID, doc.ID); err != nil {
			return doc, err
		}
		if moved {
			e.Type, e.Data = EventDocumentDeadlineChanged, deadlineData{From: old, To: updated.ExpiresAt}
			if err := doc.record(ctx, tx, e); err != nil {
				return doc, err
			}
			if updated.ExpiresAt != nil {
				if err := jobs.Enqueue(ctx, tx, jobs.KindDocumentExpire, jobs.DocumentExpire{DocumentID: doc.ID}, *updated.ExpiresAt); err != nil {
					return doc, err
				}
			}
		}
		if !replan { // the jobs that are planned still fit
			return doc, nil
		}
		// Those who wait get their reminders when they are invited.
		for _, signer := range updated.Signers {
			if slices.Contains(inTurn, signer.Status) && signer.InvitedAt != nil {
				if err := scheduleReminders(ctx, tx, updated, signer.ID, *signer.InvitedAt, e.At); err != nil {
					return doc, err
				}
			}
		}
		return doc, nil
	})
	if err != nil {
		return nil, err
	}
	return updated, nil
}

// sameMoment compares as the database keeps times: to the microsecond.
func sameMoment(a, b *time.Time) bool {
	if a == nil || b == nil {
		return a == b
	}
	return a.Truncate(time.Microsecond).Equal(b.Truncate(time.Microsecond))
}
