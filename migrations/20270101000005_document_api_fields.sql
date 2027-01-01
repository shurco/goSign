-- What a program tells about its document when it creates it: its own name for it and data of its own.

-- +goose Up

ALTER TABLE document
  ADD COLUMN external_id text NOT NULL DEFAULT '',
  ADD COLUMN metadata jsonb;

-- +goose Down

ALTER TABLE document DROP COLUMN external_id, DROP COLUMN metadata;
