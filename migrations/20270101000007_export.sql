-- The export of the whole archive: one ZIP file with the documents and templates of an organization.
-- internal/export makes it.

-- +goose Up

ALTER TABLE file DROP CONSTRAINT file_kind_check;
ALTER TABLE file ADD CONSTRAINT file_kind_check
  CHECK (kind IN ('source', 'page', 'preview', 'thumb', 'signed', 'brand', 'attachment', 'export'));

CREATE TABLE export (
  id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  organization_id uuid NOT NULL REFERENCES organization(id) ON DELETE CASCADE,
  requested_by uuid REFERENCES "user"(id) ON DELETE SET NULL, -- empty for an API key
  filter jsonb NOT NULL, -- from, to and states of the request
  state text NOT NULL DEFAULT 'pending' CHECK (state IN ('pending', 'running', 'ready', 'failed', 'expired')),
  done int NOT NULL DEFAULT 0,
  total int NOT NULL DEFAULT 0,
  file_id uuid REFERENCES file(id) ON DELETE RESTRICT,
  expires_at timestamptz,
  error text NOT NULL DEFAULT '', -- a code, never the text of an error
  created_at timestamptz NOT NULL DEFAULT now(),
  finished_at timestamptz,
  CONSTRAINT export_has_file CHECK (state <> 'ready' OR file_id IS NOT NULL AND expires_at IS NOT NULL)
);
CREATE INDEX export_on_organization ON export (organization_id, created_at DESC, id);
CREATE INDEX export_on_file_id ON export (file_id);
-- One build per organization at a time.
CREATE UNIQUE INDEX export_one_at_a_time ON export (organization_id) WHERE state IN ('pending', 'running');

-- +goose Down

-- An archive can be made again, so nothing of value is lost. The bytes stay in the storage.
DROP TABLE export;
DELETE FROM file WHERE kind = 'export';
ALTER TABLE file DROP CONSTRAINT file_kind_check;
ALTER TABLE file ADD CONSTRAINT file_kind_check
  CHECK (kind IN ('source', 'page', 'preview', 'thumb', 'signed', 'brand', 'attachment'));
