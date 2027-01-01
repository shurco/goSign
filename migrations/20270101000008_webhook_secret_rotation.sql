-- The secret before a rotation signs the deliveries for one more day, so a receiver changes over
-- without losing an event.

-- +goose Up

ALTER TABLE webhook ADD COLUMN previous_secret text NOT NULL DEFAULT ''; -- sealed, as secret
ALTER TABLE webhook ADD COLUMN previous_secret_until timestamptz;

-- +goose Down

ALTER TABLE webhook DROP COLUMN previous_secret_until;
ALTER TABLE webhook DROP COLUMN previous_secret;
