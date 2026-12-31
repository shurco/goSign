-- Files live in the table file and in the file store since the migrations before this one. The old
-- tables go. The pages and finished files of earlier versions are not moved, see the README.

-- +goose Up

-- The guard of 20261230000002_drop_submission. A template or a document of an earlier version has
-- its pages in the old folders, and the program no longer reads them.
-- +goose StatementBegin
DO $$
DECLARE
  guard record;
  found bigint;
BEGIN
  FOR guard IN SELECT * FROM (VALUES
    ('template', 'true', 'To keep it, restore the backup and run the old version. To go on, start with an empty database.'),
    ('document', 'true', 'To keep it, restore the backup and run the old version. To go on, start with an empty database.'),
    ('storage_attachment', 'true', 'To keep it, restore the backup and run the old version. To go on, start with an empty database.')
  ) AS checks (name, condition, advice)
  LOOP
    EXECUTE format('LOCK TABLE %I IN ACCESS EXCLUSIVE MODE', guard.name);
    EXECUTE format('SELECT count(*) FROM %I WHERE %s', guard.name, guard.condition) INTO found;
    IF found > 0 THEN
      RAISE EXCEPTION '% has % rows. Data of versions before 1.0 is not carried over. Nothing was deleted.
%', guard.name, found, guard.advice;
    END IF;
  END LOOP;
END $$;
-- +goose StatementEnd

DROP TABLE storage_attachment; -- each of its rows needs one in storage_blob
DROP TABLE storage_blob;

-- +goose Down

-- The structure only.
CREATE TABLE storage_blob (
  id uuid DEFAULT gen_random_uuid(),
  filename varchar NOT NULL,
  content_type varchar,
  metadata jsonb NOT NULL DEFAULT '{}'::jsonb,
  byte_size int8 NOT NULL,
  PRIMARY KEY (id)
);

CREATE TABLE storage_attachment (
  id uuid DEFAULT gen_random_uuid(),
  blob_id uuid NOT NULL,
  record_type varchar NOT NULL,
  record_id uuid NOT NULL,
  name varchar NOT NULL,
  service_name varchar NOT NULL,
  created_at timestamp DEFAULT NOW(),
  FOREIGN KEY (blob_id) REFERENCES storage_blob(id),
  PRIMARY KEY (id)
);
CREATE UNIQUE INDEX storage_attachment_uniqueness ON storage_attachment (record_type, record_id, name, blob_id);
CREATE INDEX storage_attachment_on_blob_id ON storage_attachment (blob_id);
