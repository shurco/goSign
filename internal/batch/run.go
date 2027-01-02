package batch

import (
	"cmp"
	"context"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/gofiber/fiber/v3"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/shurco/firmisto/internal/authz"
	"github.com/shurco/firmisto/internal/jobs"
	"github.com/shurco/firmisto/internal/mail"
	"github.com/shurco/firmisto/internal/queries"
	"github.com/shurco/firmisto/internal/signing"
	"github.com/shurco/firmisto/pkg/utils/webutil"
)

var (
	errNotFound         = webutil.NewError(fiber.StatusNotFound, webutil.CodeNotFound, "Bulk send not found")
	errTemplateNotFound = webutil.NewError(fiber.StatusNotFound, webutil.CodeNotFound, "Template not found")
	errErased           = webutil.NewError(fiber.StatusConflict, webutil.CodeBatchErased, "The data of this bulk send is erased")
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
		return queries.NewBatchQueries(tx).Insert(ctx, p.OrgID, b, p.UserID, table.Rows)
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

// usable refuses a batch that is not in one of the states, or whose data is erased.
func usable(b queries.Batch, states []string) error {
	if !slices.Contains(states, State(b)) {
		return stateError(State(b))
	}
	if b.ErasedAt != nil {
		return errErased
	}
	return nil
}

// change runs fn in a transaction that holds the batch alone, if it is usable in one of the states.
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
		if err := usable(b, states); err != nil {
			return err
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
	if err := usable(b, open); err != nil {
		return b, err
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
		return queries.NewBatchQueries(tx).SaveCheck(ctx, orgID, b, rows)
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
	m = m.Clean() // headers of a client, which the database can refuse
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
		// One that has just sent its last row is not in the way.
		if err := q.End(ctx, p.OrgID); err != nil {
			return err
		}
		if err := q.Start(ctx, p.OrgID, b); err != nil {
			return err
		}
		for _, row := range ready {
			if err := jobs.Enqueue(ctx, tx, jobs.KindBatchRow, jobs.BatchRow{OrgID: p.OrgID, BatchID: id, Row: row.No}, time.Time{}); err != nil {
				return err
			}
		}
		return nil
	})
	if errors.Is(err, queries.ErrBatchRunning) {
		return b, s.busy(ctx, p.OrgID)
	}
	if err != nil {
		return b, err
	}
	return s.Batch(ctx, p.OrgID, id)
}

// busy is the refusal of a start while another batch is being sent, which it names.
func (s *Service) busy(ctx context.Context, orgID string) error {
	var data map[string]any
	id, fileName, err := queries.NewBatchQueries(s.pool).Running(ctx, orgID)
	switch {
	case err == nil:
		data = map[string]any{"id": id, "file_name": fileName}
	case !errors.Is(err, pgx.ErrNoRows): // else it has ended meanwhile
		return err
	}
	return webutil.NewErrorData(fiber.StatusConflict, webutil.CodeBatchRunning, "Another bulk send is being sent", data)
}

// Cancel stops the rows that have not gone yet. The documents that are sent stay.
func (s *Service) Cancel(ctx context.Context, orgID, id string) (queries.Batch, error) {
	states := []string{queries.BatchDraft, queries.BatchChecked, queries.BatchRunning}
	err := s.change(ctx, orgID, id, states, func(tx pgx.Tx) error {
		return queries.NewBatchQueries(tx).Cancel(ctx, orgID, id)
	})
	if err != nil {
		return queries.Batch{}, err
	}
	return s.Batch(ctx, orgID, id)
}
