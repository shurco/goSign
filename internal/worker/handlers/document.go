package handlers

import (
	"context"

	"github.com/shurco/firmisto/internal/batch"
	"github.com/shurco/firmisto/internal/config"
	"github.com/shurco/firmisto/internal/files"
	"github.com/shurco/firmisto/internal/jobs"
	"github.com/shurco/firmisto/internal/queries"
	"github.com/shurco/firmisto/internal/signing"
)

// documents is made for each job: Register can run before the database and the settings are there.
func documents() *signing.Service { return documentsWith(nil) }

func documentsWith(store *files.Store) *signing.Service {
	return signing.New(queries.DB.Pool, signing.Options{AppURL: config.Data().AppURL, Files: store})
}

func documentExpire(ctx context.Context, _ jobs.Job, p jobs.DocumentExpire) error {
	return documents().Expire(ctx, p.DocumentID)
}

func signerRemind(ctx context.Context, _ jobs.Job, p jobs.SignerRemind) error {
	return documents().AutoRemind(ctx, p)
}

func signingNotify(store *files.Store) func(context.Context, jobs.Job, jobs.SigningNotify) error {
	return func(ctx context.Context, job jobs.Job, p jobs.SigningNotify) error {
		return documentsWith(store).Notify(ctx, job.ID, p)
	}
}

func batchRow(ctx context.Context, job jobs.Job, p jobs.BatchRow) error {
	return batch.New(queries.DB.Pool, documents()).SendRow(ctx, p, jobs.IsFinal(job, nil))
}
