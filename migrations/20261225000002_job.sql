-- The queue of background jobs: emails, webhooks and other work that must survive a restart.
-- internal/queries/job.go holds the queries, internal/jobs runs the jobs in the worker.

-- +goose Up

CREATE TABLE job (
  id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  kind text NOT NULL,
  payload jsonb NOT NULL, -- never a token, a password or another secret
  dedup_key text,
  status text NOT NULL DEFAULT 'queued' CHECK (status IN ('queued', 'running', 'done', 'dead')),
  attempts int NOT NULL DEFAULT 0, -- counted when a worker takes the job
  run_at timestamptz NOT NULL,
  locked_until timestamptz,
  last_error text,
  created_at timestamptz NOT NULL DEFAULT now(),
  finished_at timestamptz
);

CREATE UNIQUE INDEX job_on_dedup_key ON job (kind, dedup_key) WHERE dedup_key IS NOT NULL;
CREATE INDEX job_on_run_at ON job (run_at) WHERE status IN ('queued', 'running');
CREATE INDEX job_on_finished_at ON job (status, finished_at) WHERE status IN ('done', 'dead');

-- +goose Down

-- Unfinished jobs would be lost, so Down stops if there are any. The history of finished jobs goes.
LOCK TABLE job IN ACCESS EXCLUSIVE MODE;
-- +goose StatementBegin
DO $$
DECLARE
  unfinished bigint;
BEGIN
  SELECT count(*) INTO unfinished FROM job WHERE status IN ('queued', 'running');
  IF unfinished > 0 THEN
    RAISE EXCEPTION 'The table job has % unfinished jobs. This migration changed nothing. Let the worker finish them or delete them, and run the migration again.', unfinished;
  END IF;
END $$;
-- +goose StatementEnd

DROP TABLE job;
