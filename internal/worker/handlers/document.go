package handlers

import (
	"context"

	"github.com/shurco/gosign/internal/batch"
	"github.com/shurco/gosign/internal/config"
	"github.com/shurco/gosign/internal/jobs"
	"github.com/shurco/gosign/internal/queries"
	"github.com/shurco/gosign/internal/signing"
)

// documents is made for each job: Register can run before the database and the settings are there.
func documents() *signing.Service {
	return signing.New(queries.DB.Pool, signing.Options{AppURL: config.Data().AppURL})
}

func documentExpire(ctx context.Context, _ jobs.Job, p jobs.DocumentExpire) error {
	return documents().Expire(ctx, p.DocumentID)
}

func signerRemind(ctx context.Context, _ jobs.Job, p jobs.SignerRemind) error {
	return documents().AutoRemind(ctx, p)
}

func signingNotify(ctx context.Context, job jobs.Job, p jobs.SigningNotify) error {
	return documents().Notify(ctx, job.ID, p)
}

func batchRow(ctx context.Context, job jobs.Job, p jobs.BatchRow) error {
	return batch.New(queries.DB.Pool, documents()).SendRow(ctx, p, jobs.IsFinal(job, nil))
}
