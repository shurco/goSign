-- A template keeps one form, the same as the snapshot of a sent document (internal/docform), in the place of
-- schema, fields and submitters. Its revision tells the changes of two authors apart.

-- +goose Up

-- The guard of 20261230000002_drop_submission. Templates of the old shape are not translated.
-- +goose StatementBegin
DO $$
DECLARE
  guard record;
  found bigint;
BEGIN
  FOR guard IN SELECT * FROM (VALUES
    ('template', 'true', 'To keep it, restore the backup and run the old version. To go on, start with an empty database.')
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

ALTER TABLE template
  ADD COLUMN content jsonb NOT NULL DEFAULT '{"version": 1}'::jsonb,
  ADD COLUMN revision bigint NOT NULL DEFAULT 1,
  DROP COLUMN schema,
  DROP COLUMN fields,
  DROP COLUMN submitters;

-- +goose Down

-- The structure only. The templates come back from a backup.
ALTER TABLE template
  ADD COLUMN schema jsonb NOT NULL DEFAULT '{}'::jsonb,
  ADD COLUMN fields jsonb NOT NULL DEFAULT '{}'::jsonb,
  ADD COLUMN submitters jsonb NOT NULL DEFAULT '{}'::jsonb,
  DROP COLUMN content,
  DROP COLUMN revision;
