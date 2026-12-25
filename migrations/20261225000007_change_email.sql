-- A change of the email address waits here until the link in the email to the new address is opened.
-- A user has one such row at most: only the last request counts.

-- +goose Up

ALTER TABLE email_verification_token
  ADD COLUMN new_email varchar(255), -- empty in a row that verifies the present address
  ADD COLUMN session_version int;    -- of the user at the request: a new password ends the request too
CREATE UNIQUE INDEX email_verification_token_on_change ON email_verification_token (user_id) WHERE new_email IS NOT NULL;

-- +goose Down

-- The version before would take these links for ones that verify the present address. Who still
-- wants the change asks for it again.
DELETE FROM email_verification_token WHERE new_email IS NOT NULL;
DROP INDEX email_verification_token_on_change;
ALTER TABLE email_verification_token DROP COLUMN new_email, DROP COLUMN session_version;
