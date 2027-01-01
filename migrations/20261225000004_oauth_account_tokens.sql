-- The tokens of Google and GitHub were stored as plain text, and nothing reads them: Firmisto asks the
-- provider who the person is at sign-in and never calls it again. They go without a check for filled
-- rows, because nobody entered them and every sign-in brings new ones. The links to the accounts stay.

-- +goose Up

ALTER TABLE oauth_account
  DROP COLUMN access_token,
  DROP COLUMN refresh_token,
  DROP COLUMN expires_at;

-- +goose Down

-- The columns come back empty, and the version before fills them at the next link of an account.
ALTER TABLE oauth_account
  ADD COLUMN access_token text,
  ADD COLUMN refresh_token text,
  ADD COLUMN expires_at timestamp;
