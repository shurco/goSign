// Package export makes one ZIP file with the whole archive of an organization: its documents with their
// finished files or, without one, their pages, journals, answers and attachments, its templates, an index
// and the checksums. It can be checked without goSign, see README.txt.
//
// A request adds a row of the table export and the job export.build. The worker writes the archive straight
// into the storage, so its size does not matter to the memory. A failure begins it again from the start.
package export

import (
	"context"
	"errors"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/shurco/gosign/internal/files"
	"github.com/shurco/gosign/internal/jobs"
	"github.com/shurco/gosign/internal/queries"
	"github.com/shurco/gosign/internal/signing"
)

// Kept is how long a finished archive can be downloaded.
const Kept = 7 * 24 * time.Hour

// MaxReady is how many archives of an organization can be there to download: each is a copy of its files.
const MaxReady = 3

// ErrLimit means that the organization has MaxReady archives already. One has to be deleted, or to expire.
var ErrLimit = errors.New("export: too many exports are ready")

// States are the states of documents that an export can have.
var States = []string{
	signing.DocumentCompleted, signing.DocumentSent, signing.DocumentDeclined, signing.DocumentExpired,
	signing.DocumentVoided, signing.DocumentDraft,
}

// Check returns the filter in its stored form, or what is wrong with it by the name of the field.
func Check(f queries.ExportFilter) (queries.ExportFilter, map[string]string) {
	problems := map[string]string{}
	for field, day := range map[string]string{"from": f.From, "to": f.To} { // PostgreSQL has no year 0, hence < "1"
		if _, err := time.Parse(time.DateOnly, day); day != "" && (err != nil || day < "1") {
			problems[field] = "The date is written as YYYY-MM-DD"
		}
	}
	if len(problems) == 0 && f.From != "" && f.To != "" && f.From > f.To {
		problems["to"] = "The last day is before the first one"
	}
	states := slices.Compact(slices.Sorted(slices.Values(f.States)))
	if len(states) == 0 || slices.ContainsFunc(states, func(state string) bool { return !slices.Contains(States, state) }) {
		problems["states"] = "Choose at least one of completed, sent, declined, expired, voided, draft"
	}
	f.States = states
	return f, problems
}

// Service makes and removes exports.
type Service struct {
	pool      *pgxpool.Pool
	store     *files.Store
	documents *signing.Service
	exports   *queries.ExportQueries
}

// New creates the service.
func New(pool *pgxpool.Pool, store *files.Store, documents *signing.Service) *Service {
	return &Service{pool: pool, store: store, documents: documents, exports: queries.NewExportQueries(pool)}
}

// Request stores a new export and the job that builds it. It gives queries.ErrExportRunning while another
// one of the organization is not finished, and ErrLimit with MaxReady archives. If the id is there
// already, it changes nothing.
func (s *Service) Request(ctx context.Context, orgID, id, userID string, f queries.ExportFilter) (queries.Export, error) {
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		exports := queries.NewExportQueries(tx)
		if err := exports.Add(ctx, orgID, id, userID, f); err != nil {
			return err
		}
		// Counted after Add: only one build can be unfinished, so now no other one can become ready.
		ready, err := exports.Ready(ctx, orgID, id)
		if err != nil {
			return err
		}
		if ready >= MaxReady {
			return ErrLimit
		}
		return jobs.Enqueue(ctx, tx, jobs.KindExportBuild, jobs.Export{OrgID: orgID, ExportID: id}, time.Time{})
	})
	if err != nil {
		return queries.Export{}, err
	}
	return s.exports.Get(ctx, orgID, id)
}

// URL is the address with which a browser downloads the archive of an export, empty without one. It holds for
// a short time and needs no sign-in, so it is only for one who may manage exports.
func (s *Service) URL(e queries.Export) string {
	if e.FileID == "" {
		return ""
	}
	return s.store.ArchiveURL(e.FileID)
}

// Delete removes an export of the organization with its file. A build that runs notices it and stops.
// It gives pgx.ErrNoRows if the organization has no such export.
func (s *Service) Delete(ctx context.Context, orgID, id string) error {
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		fileID, err := queries.NewExportQueries(tx).Delete(ctx, orgID, id)
		if err != nil || fileID == "" {
			return err
		}
		return s.remove(ctx, tx, orgID, fileID)
	})
}

// Sweep removes the files of the exports that are too old, and ends those that no job works on. The worker
// calls it regularly.
func (s *Service) Sweep(ctx context.Context) error {
	if err := s.exports.FailStale(ctx, jobs.KindExportBuild, reasonFailed); err != nil {
		return err
	}
	old, err := s.exports.Expired(ctx)
	if err != nil {
		return err
	}
	for _, e := range old { // each on its own: one that cannot be removed keeps no other one
		err = errors.Join(err, s.expire(ctx, e))
	}
	return err
}

func (s *Service) expire(ctx context.Context, e queries.ExportFile) error {
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		err := queries.NewExportQueries(tx).Expire(ctx, e.OrgID, e.FileID)
		if errors.Is(err, pgx.ErrNoRows) { // deleted, or another worker was first
			return nil
		}
		if err != nil {
			return err
		}
		return s.remove(ctx, tx, e.OrgID, e.FileID)
	})
}

// remove deletes the row of the file of an export and its bytes. The bytes go before tx commits: if they
// cannot go, or the process dies, the rows stay and the removal is tried again.
func (s *Service) remove(ctx context.Context, tx pgx.Tx, orgID, fileID string) error {
	f, err := queries.NewFileQueries(tx).DeleteFile(ctx, orgID, fileID)
	if err != nil {
		return err
	}
	return s.store.DiscardWith(ctx, tx, f)
}
