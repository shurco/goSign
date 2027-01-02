-- Links in emails are stored as SHA-256 hashes, and secrets are stored encrypted with
-- FIRMISTO_SECRET_KEY. Secrets written before stay as they are: SQL has no key to encrypt them, so
-- the server asks for each one again when it needs it.

-- +goose Up

-- One-time links: who still needs one asks for another.
DELETE FROM password_reset_token;
DELETE FROM email_verification_token;

ALTER TABLE webhook ALTER COLUMN secret TYPE text; -- an encrypted secret can be longer than 255

-- +goose Down

-- The version before looks for the token itself, so a hash that somebody has read here would work
-- as a link.
DELETE FROM password_reset_token;
DELETE FROM email_verification_token;

-- webhook.secret stays text: varchar(255) may be too short for the encrypted secrets, and the
-- version before works with both.
