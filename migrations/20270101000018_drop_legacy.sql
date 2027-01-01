-- +goose Up
-- The tenant migration (20261224000001) kept these for the way back. They hold ids only, and
-- going back from a release is a restore of a backup.
DROP TABLE legacy_account;
DROP TABLE legacy_user_account;
DROP TABLE legacy_template_folder;

-- +goose Down
-- Empty: the Down of the tenant migration reads them.
CREATE TABLE legacy_account (
  id uuid PRIMARY KEY,
  type varchar(20) NOT NULL
);
CREATE TABLE legacy_user_account (
  user_id uuid PRIMARY KEY,
  account_id uuid NOT NULL
);
CREATE TABLE legacy_template_folder (
  id uuid PRIMARY KEY,
  source_id uuid NOT NULL
);
