package batch

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/gofiber/fiber/v3"
	"github.com/jackc/pgx/v5"

	"github.com/shurco/gosign/internal/authz"
	"github.com/shurco/gosign/internal/jobs"
	"github.com/shurco/gosign/internal/queries"
	"github.com/shurco/gosign/internal/signing"
)

// failTimeout is for the mark of a failed row, which outlives the time of its job.
const failTimeout = 5 * time.Second

// notSent is what a failed row says when the reason is not for the sender.
const notSent = "The document could not be sent"

var errSenderRevoked = fiber.NewError(fiber.StatusForbidden, "The sender may not send documents any more")

// SendRow makes and sends the document of a row, and marks the row in the same transaction: a row that
// is cancelled or sent is left alone, so a repeated job sends nothing twice. Cancel waits for it.
//
// A refusal of the document ends the row as failed, and so does an error of the last attempt.
func (s *Service) SendRow(ctx context.Context, p jobs.BatchRow, last bool) error {
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error { return s.sendRow(ctx, tx, p) })
	if err == nil {
		return nil
	}
	refusal, isRefusal := errors.AsType[*fiber.Error](err)
	refused := isRefusal && refusal.Code < fiber.StatusInternalServerError
	if !refused && !last {
		return err
	}
	// The error of a database or of a program is not for the sender.
	message := notSent
	if isRefusal {
		message = refusal.Message
	}
	// The time of the job can be what has run out.
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), failTimeout)
	defer cancel()
	failure := queries.NewBatchQueries(s.pool).FinishRow(ctx, p.OrgID, p.BatchID, p.Row, queries.RowFailed,
		[]queries.RowError{{Code: codeSendFailed, Message: message}})
	if failure != nil {
		return errors.Join(err, failure)
	}
	if refused {
		return nil
	}
	return err
}

func (s *Service) sendRow(ctx context.Context, tx pgx.Tx, p jobs.BatchRow) error {
	q := queries.NewBatchQueries(tx)
	// The order of the locks is the one of Cancel: the batch, then the row.
	state, err := q.Lock(ctx, p.OrgID, p.BatchID, false)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil || state != queries.BatchRunning {
		return err
	}
	row, err := q.LockRow(ctx, p.OrgID, p.BatchID, p.Row)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil || row.State != queries.RowReady {
		return err
	}
	document, err := s.signing.Reserve(ctx, tx, p.OrgID, row.DocumentID)
	if err != nil {
		return fmt.Errorf("batch: reserve the document of a row: %w", err)
	}
	if document == nil {
		b, err := q.Batch(ctx, p.OrgID, p.BatchID)
		if err != nil {
			return err
		}
		in, problems := plan{batch: b}.input(row.Cells)
		if len(problems) > 0 {
			return fiber.NewError(fiber.StatusUnprocessableEntity, problems[0].Message)
		}
		in.ID = row.DocumentID
		sender, err := s.sender(ctx, b)
		if err != nil {
			return err
		}
		if !sender.Can(authz.DocumentWrite) {
			return errSenderRevoked
		}
		if _, err := s.signing.CreateIn(ctx, tx, sender, in, signing.Meta{IP: b.StartedIP, UserAgent: b.StartedAgent}); err != nil {
			return err
		}
	}
	return q.FinishRow(ctx, p.OrgID, p.BatchID, p.Row, queries.RowSent, nil)
}

// sender is whoever has started the batch, with the rights of now: a member who has left, and a key that
// is off, expired or deleted, have no role.
func (s *Service) sender(ctx context.Context, b queries.Batch) (authz.Principal, error) {
	sender := authz.Principal{Kind: authz.KindUser, OrgID: b.OrganizationID, UserID: b.StartedBy}
	if b.StartedKeyID != "" {
		sender.Kind, sender.KeyID = authz.KindAPIKey, b.StartedKeyID
		keys, err := queries.NewAPIKeyRepository(s.pool).List(ctx, b.OrganizationID)
		if err != nil {
			return sender, err
		}
		for _, key := range keys {
			if key.ID == b.StartedKeyID && key.Enabled && (key.ExpiresAt == nil || key.ExpiresAt.After(time.Now())) {
				sender.Role = key.Role
			}
		}
		return sender, nil
	}
	if b.StartedBy == "" { // the user is gone
		return sender, nil
	}
	membership, err := (&queries.MembershipQueries{Pool: s.pool}).Resolve(ctx, b.OrganizationID, b.StartedBy)
	if errors.Is(err, pgx.ErrNoRows) {
		return sender, nil
	}
	sender.Role = membership.Role
	return sender, err
}
