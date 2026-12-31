-- The files of organizations: the row is here, the bytes are on the local disk or in S3, see
-- internal/files.

-- +goose Up

CREATE TABLE file (
  id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  organization_id uuid NOT NULL REFERENCES organization(id) ON DELETE RESTRICT,
  kind text NOT NULL CHECK (kind IN ('source', 'page', 'preview', 'thumb', 'signed', 'brand')),
  parent_id uuid REFERENCES file(id) ON DELETE CASCADE, -- the page of a preview and of a thumbnail
  backend text NOT NULL CHECK (backend IN ('local', 's3')), -- old files stay readable after a change of the storage
  storage_key text NOT NULL,
  sha256 bytea NOT NULL,
  size bigint NOT NULL,
  mime text NOT NULL,
  width double precision NOT NULL DEFAULT 0, -- points of a page, pixels of a picture
  height double precision NOT NULL DEFAULT 0,
  created_at timestamptz NOT NULL DEFAULT now(),
  UNIQUE (backend, storage_key)
);
CREATE INDEX file_on_parent_id ON file (parent_id);
CREATE INDEX file_on_organization_kind ON file (organization_id, kind);

-- The finished file. The trigger tg_frozen lets it come after the document was sent.
ALTER TABLE document ADD COLUMN file_id uuid REFERENCES file(id) ON DELETE RESTRICT;
CREATE INDEX document_on_file_id ON document (file_id);

-- +goose Down

-- Files of people would be lost, so Down stops if there are any.
LOCK TABLE file IN ACCESS EXCLUSIVE MODE;
-- +goose StatementBegin
DO $$
DECLARE
  found bigint;
BEGIN
  SELECT count(*) INTO found FROM file;
  IF found > 0 THEN
    RAISE EXCEPTION 'The table file has % row(s). The version before cannot keep them. This migration changed nothing.', found;
  END IF;
END $$;
-- +goose StatementEnd

ALTER TABLE document DROP COLUMN file_id;
DROP TABLE file;
