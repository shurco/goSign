-- One running bulk send per organization, and the erasure of the data of its rows 30 days after it ends.

-- +goose Up

ALTER TABLE batch
  ADD COLUMN ended_at timestamptz, -- all is sent, or it is cancelled
  ADD COLUMN erased_at timestamptz; -- the data of the rows and the columns are gone

-- A batch stays running after its last row, see batch.State: ended_at tells the two apart.
UPDATE batch b SET ended_at = now()
WHERE state = 'cancelled'
  OR state = 'running' AND NOT EXISTS (SELECT 1 FROM batch_row WHERE batch_id = b.id AND state = 'ready');

CREATE UNIQUE INDEX batch_one_running ON batch (organization_id) WHERE state = 'running' AND ended_at IS NULL;

-- +goose Down

DROP INDEX batch_one_running;
ALTER TABLE batch DROP COLUMN ended_at, DROP COLUMN erased_at;
