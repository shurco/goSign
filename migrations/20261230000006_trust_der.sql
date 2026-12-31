-- A chain of certificates needs the certificates themselves. The table had only their names and hashes.
-- The worker downloads the lists again at its next hourly run, because the table is empty.

-- +goose Up

DELETE FROM trust_list;
DROP INDEX trust_list_aki;
ALTER TABLE trust_list DROP COLUMN aki, DROP COLUMN ski, ADD COLUMN der bytea NOT NULL;

-- +goose Down

DELETE FROM trust_list;
ALTER TABLE trust_list DROP COLUMN der, ADD COLUMN aki varchar NOT NULL, ADD COLUMN ski varchar NOT NULL;
CREATE INDEX trust_list_aki ON trust_list USING btree (aki);
