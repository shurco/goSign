package batch

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/gofiber/fiber/v3"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/shurco/gosign/internal/authz"
	"github.com/shurco/gosign/internal/jobs"
	"github.com/shurco/gosign/internal/mail"
	"github.com/shurco/gosign/internal/queries"
	"github.com/shurco/gosign/internal/signing"
	"github.com/shurco/gosign/pkg/utils/webutil"
)

var (
	errNotFound         = webutil.NewError(fiber.StatusNotFound, webutil.CodeNotFound, "Bulk send not found")
	errTemplateNotFound = webutil.NewError(fiber.StatusNotFound, webutil.CodeNotFound, "Template not found")
)

// Service changes batches. Every method takes the organization of the caller and finds nothing of another one.
type Service struct {
	pool    *pgxpool.Pool
	signing *signing.Service
}

// New creates the service.
func New(pool *pgxpool.Pool, documents *signing.Service) *Service {
	return &Service{pool: pool, signing: documents}
}

// Batch returns a batch of the organization.
func (s *Service) Batch(ctx context.Context, orgID, id string) (queries.Batch, error) {
	b, err := queries.NewBatchQueries(s.pool).Batch(ctx, orgID, id)
	if errors.Is(err, pgx.ErrNoRows) {
		err = errNotFound
	}
	return b, err
}

// Template returns the template of a new or unchecked batch.
func (s *Service) Template(ctx context.Context, orgID, id string) (*queries.StoredTemplate, error) {
	if id == "" {
		return nil, errTemplateNotFound
	}
	template, err := (&queries.TemplateQueries{Pool: s.pool}).Template(ctx, orgID, id)
	if errors.Is(err, pgx.ErrNoRows) {
		err = errTemplateNotFound
	}
	return template, err
}

// Create stores a file that is sent with a template, and returns the batch. If the organization has a
// batch with the id already, it returns that one.
func (s *Service) Create(ctx context.Context, p authz.Principal, id, templateID, fileName string, table Table) (queries.Batch, error) {
	template, err := s.Template(ctx, p.OrgID, templateID)
	if err != nil {
		return queries.Batch{}, err
	}
	if len(template.Content.Roles) == 0 || len(template.Content.Pages) == 0 {
		return queries.Batch{}, webutil.NewError(fiber.StatusUnprocessableEntity, webutil.CodeFieldsInvalid,
			"The template has no signers or no pages")
	}
	b := queries.Batch{
		ID: id, OrganizationID: p.OrgID, TemplateID: templateID, FileName: fileName,
		Delimiter: table.Delimiter, Columns: table.Columns, Total: len(table.Rows),
	}
	err = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		return queries.NewBatchQueries(tx).Insert(ctx, b, p.UserID, table.Rows)
	})
	if err != nil {
		return queries.Batch{}, err
	}
	return s.Batch(ctx, p.OrgID, id)
}

func stateError(state string) error {
	return webutil.NewErrorData(fiber.StatusConflict, webutil.CodeBatchState,
		"The bulk send is not in a state for this", map[string]any{"state": state})
}

// State is the state of a batch as the sender sees it: done once no row of a running one is left.
func State(b queries.Batch) string {
	if b.State == queries.BatchRunning && b.Counts[queries.RowReady] == 0 {
		return "done"
	}
	return b.State
}

// change runs fn in a transaction that holds the batch alone, if the sender sees it in one of the states.
func (s *Service) change(ctx context.Context, orgID, id string, states []string, fn func(tx pgx.Tx) error) error {
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		q := queries.NewBatchQueries(tx)
		_, err := q.Lock(ctx, orgID, id, true)
		if errors.Is(err, pgx.ErrNoRows) {
			return errNotFound
		}
		if err != nil {
			return err
		}
		b, err := q.Batch(ctx, orgID, id) // under the lock, so no row goes meanwhile
		if err != nil {
			return err
		}
		if !slices.Contains(states, State(b)) {
			return stateError(State(b))
		}
		return fn(tx)
	})
}

// SaveMapping checks the choice of columns and every row with the template as it is now, and keeps both.
// It makes no document. The rows can be checked again until the batch is started.
func (s *Service) SaveMapping(ctx context.Context, orgID, id string, mapping map[string]int, options queries.BatchOptions) (queries.Batch, error) {
	b, err := s.Batch(ctx, orgID, id)
	if err != nil {
		return b, err
	}
	open := []string{queries.BatchDraft, queries.BatchChecked}
	if !slices.Contains(open, b.State) {
		return b, stateError(State(b))
	}
	template, err := s.Template(ctx, orgID, b.TemplateID)
	if err != nil {
		return b, err
	}
	form := template.Content
	form.Title = cmp.Or(strings.TrimSpace(form.Title), template.Name)
	if problems := checkMapping(Targets(form), mapping, len(b.Columns)); len(problems) > 0 {
		return b, webutil.NewErrorData(fiber.StatusUnprocessableEntity, webutil.CodeFieldsInvalid,
			"The columns cannot be used so", map[string]any{"fields": problems})
	}
	b.Mapping, b.Options, b.Form = mapping, options, &form

	rows, err := queries.NewBatchQueries(s.pool).Rows(ctx, orgID, id, "", 0, MaxRows)
	if err != nil {
		return b, err
	}
	if err := check(ctx, s.signing, b, rows); err != nil {
		return b, err
	}
	err = s.change(ctx, orgID, id, open, func(tx pgx.Tx) error {
		return queries.NewBatchQueries(tx).SaveCheck(ctx, b, rows)
	})
	if err != nil {
		return b, err
	}
	return s.Batch(ctx, orgID, id)
}

// Start sends the ready rows of a checked batch, a job each. Whoever starts it is the sender of the documents.
func (s *Service) Start(ctx context.Context, p authz.Principal, id string, m signing.Meta) (queries.Batch, error) {
	b, err := s.Batch(ctx, p.OrgID, id)
	if err != nil {
		return b, err
	}
	if err := mail.Require(ctx); err != nil {
		return b, err
	}
	b.StartedBy, b.StartedKeyID, b.StartedIP, b.StartedAgent = p.UserID, p.KeyID, m.IP, m.UserAgent
	err = s.change(ctx, p.OrgID, id, []string{queries.BatchChecked}, func(tx pgx.Tx) error {
		q := queries.NewBatchQueries(tx)
		ready, err := q.Rows(ctx, p.OrgID, id, queries.RowReady, 0, MaxRows)
		if err != nil {
			return err
		}
		if len(ready) == 0 {
			return webutil.NewError(fiber.StatusUnprocessableEntity, webutil.CodeFieldsInvalid, "No row can be sent")
		}
		if err := q.Start(ctx, b); err != nil {
			return err
		}
		for _, row := range ready {
			if err := jobs.Enqueue(ctx, tx, jobs.KindBatchRow, jobs.BatchRow{OrgID: p.OrgID, BatchID: id, Row: row.No}, time.Time{}); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return b, err
	}
	return s.Batch(ctx, p.OrgID, id)
}

// Cancel stops the rows that have not gone yet. The documents that are sent stay.
func (s *Service) Cancel(ctx context.Context, orgID, id string) (queries.Batch, error) {
	states := []string{queries.BatchDraft, queries.BatchChecked, queries.BatchRunning}
	err := s.change(ctx, orgID, id, states, func(tx pgx.Tx) error {
		return queries.NewBatchQueries(tx).Cancel(ctx, id)
	})
	if err != nil {
		return queries.Batch{}, err
	}
	return s.Batch(ctx, orgID, id)
}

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
	message := "The document could not be sent"
	if isRefusal {
		message = refusal.Message
	}
	failure := queries.NewBatchQueries(s.pool).FinishRow(ctx, p.BatchID, p.Row, queries.RowFailed,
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
	row, err := q.LockRow(ctx, p.BatchID, p.Row)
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
		sender := authz.Principal{Kind: authz.KindUser, OrgID: p.OrgID, UserID: b.StartedBy}
		if b.StartedKeyID != "" {
			sender.Kind, sender.KeyID = authz.KindAPIKey, b.StartedKeyID
		}
		if _, err := s.signing.CreateIn(ctx, tx, sender, in, signing.Meta{IP: b.StartedIP, UserAgent: b.StartedAgent}); err != nil {
			return err
		}
	}
	return q.FinishRow(ctx, p.BatchID, p.Row, queries.RowSent, nil)
}
