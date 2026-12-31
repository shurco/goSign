-- The files that signers attach to the fields of the type "file".

-- +goose Up

ALTER TABLE file DROP CONSTRAINT file_kind_check;
ALTER TABLE file ADD CONSTRAINT file_kind_check CHECK (kind IN ('source', 'page', 'preview', 'thumb', 'signed', 'brand', 'attachment'));
ALTER TABLE file
  ADD COLUMN signer_id uuid REFERENCES signer(id) ON DELETE CASCADE, -- who attached it
  ADD COLUMN field_id text NOT NULL DEFAULT '', -- the field of the form that it answers
  ADD COLUMN name text NOT NULL DEFAULT ''; -- as the signer has named it
-- A field has one file of a signer: the next one takes its place.
CREATE UNIQUE INDEX file_on_signer_field ON file (signer_id, field_id) WHERE signer_id IS NOT NULL;

-- +goose Down

-- The bytes stay in the storage.
DELETE FROM file WHERE kind = 'attachment';
DROP INDEX file_on_signer_field;
ALTER TABLE file DROP COLUMN signer_id, DROP COLUMN field_id, DROP COLUMN name;
ALTER TABLE file DROP CONSTRAINT file_kind_check;
ALTER TABLE file ADD CONSTRAINT file_kind_check CHECK (kind IN ('source', 'page', 'preview', 'thumb', 'signed', 'brand'));
