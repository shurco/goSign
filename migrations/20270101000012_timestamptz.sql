-- A column without a time zone holds the wall clock of whoever wrote it: NOW() writes that of the
-- database, a value of the server that of its process. The API read both as UTC. Every column keeps an
-- instant now. A value that exists is taken as a wall clock of the database.

-- +goose Up
-- +goose StatementBegin
DO $$
DECLARE c record;
BEGIN
  FOR c IN
    SELECT i.table_name, i.column_name FROM information_schema.columns i
    JOIN information_schema.tables t USING (table_schema, table_name)
    WHERE i.table_schema = 'public' AND t.table_type = 'BASE TABLE' AND i.data_type = 'timestamp without time zone'
      AND i.table_name !~ 'db_version' -- the tables of goose
  LOOP
    EXECUTE format('ALTER TABLE %I ALTER COLUMN %I TYPE timestamptz', c.table_name, c.column_name);
  END LOOP;
END $$;
-- +goose StatementEnd

-- +goose Down
-- The type stays: which columns had no time zone is not kept. The version before works with it while
-- the database runs in UTC.
SELECT 1;
