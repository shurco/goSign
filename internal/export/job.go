package export

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/shurco/firmisto/internal/files"
	"github.com/shurco/firmisto/internal/jobs"
	"github.com/shurco/firmisto/internal/queries"
	"github.com/shurco/firmisto/pkg/logging"
)

// The reasons why an export has no file. The row keeps one of them and never the text of an error.
const (
	reasonStorage = "storage"      // the archive could not be stored
	reasonDamaged = "file_damaged" // a file that belongs into the archive is gone or changed
	reasonFailed  = "failed"
)

const (
	// maxTries: a build takes long and blocks the next one of the organization, so it is not tried for days.
	maxTries       = 3
	cleanUpTimeout = 5 * time.Second
)

// errGone means that nobody waits for the archive: the export was deleted, or another attempt finished it.
var errGone = errors.New("export: nobody waits for the archive")

// Run is the job export.build.
func (s *Service) Run(ctx context.Context, job jobs.Job, p jobs.Export) error {
	err := s.build(ctx, p)
	if err == nil || errors.Is(err, errGone) {
		return nil
	}
	reason, permanent := explain(err)
	// A worker that stops gives the attempt back.
	if errors.Is(ctx.Err(), context.Canceled) && !permanent {
		return err
	}
	if permanent || job.Attempt >= maxTries {
		err = jobs.Permanent(err)
	}
	if !jobs.IsFinal(job, err) {
		return err
	}
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), cleanUpTimeout) // the time of the job may be over
	defer cancel()
	if unsaved := s.exports.Fail(ctx, p.OrgID, p.ExportID, reason); unsaved != nil {
		logging.Log.Err(unsaved).Str("export_id", p.ExportID).Str("reason", reason).Msg("The export does not say that it has no file")
	}
	return err
}

func explain(err error) (reason string, permanent bool) {
	switch {
	case errors.Is(err, files.ErrStorage): // first: a folder that is gone is not a damaged file
		return reasonStorage, false
	case errors.Is(err, files.ErrCorrupted), errors.Is(err, fs.ErrNotExist):
		return reasonDamaged, true
	}
	return reasonFailed, false
}

func (s *Service) build(ctx context.Context, p jobs.Export) error {
	e, err := s.exports.Get(ctx, p.OrgID, p.ExportID)
	if errors.Is(err, pgx.ErrNoRows) {
		return errGone
	}
	if err != nil {
		return err
	}
	documents, err := s.exports.Documents(ctx, p.OrgID, e.Filter)
	if err != nil {
		return err
	}
	if err := s.exports.Start(ctx, p.OrgID, p.ExportID, len(documents)); err != nil {
		return gone(err)
	}

	archive, err := s.store.PutStream(ctx, files.In{OrgID: p.OrgID, Kind: files.KindExport, MIME: "application/zip"},
		func(w io.Writer) error { return s.write(ctx, w, p, documents) })
	if err != nil {
		return err
	}
	return s.publish(ctx, p, e.RequestedBy, archive)
}

// gone turns the answer of a change that found no running export into errGone.
func gone(err error) error {
	if errors.Is(err, pgx.ErrNoRows) {
		return errGone
	}
	return err
}

// publish gives the export its file and asks for the email about it, all or nothing.
func (s *Service) publish(ctx context.Context, p jobs.Export, requestedBy string, archive files.File) error {
	committing := false
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if err := queries.NewFileQueries(tx).AddFile(ctx, p.OrgID, archive); err != nil {
			return err
		}
		if err := queries.NewExportQueries(tx).Finish(ctx, p.OrgID, p.ExportID, archive.ID, Kept); err != nil {
			return gone(err)
		}
		if requestedBy != "" { // an API key has no mailbox
			if err := jobs.Enqueue(ctx, tx, jobs.KindExportReady, p, time.Time{}); err != nil {
				return err
			}
		}
		committing = true
		return nil
	})
	if err == nil {
		return nil
	}
	// Without an answer to the commit the row may be there, and then the bytes must stay.
	if _, refused := errors.AsType[*pgconn.PgError](err); !committing || refused {
		if discard := s.store.Discard(ctx, archive); discard != nil {
			err = errors.Join(err, fmt.Errorf("export: %w", discard))
		}
	}
	return err
}
