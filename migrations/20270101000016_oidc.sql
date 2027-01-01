-- Sign-in through one OpenID Connect provider takes the place of the sign-in with Google and GitHub. A
-- person is known by the issuer and the subject of the provider, and an account made by it has no password.

-- +goose Up

-- The guard of 20261230000002_drop_submission. Links to Google and GitHub are not carried over.
-- +goose StatementBegin
DO $$
DECLARE
  found bigint;
BEGIN
  LOCK TABLE oauth_account IN ACCESS EXCLUSIVE MODE;
  SELECT count(*) INTO found FROM oauth_account;
  IF found > 0 THEN
    RAISE EXCEPTION 'oauth_account has % rows. Data of versions before 1.0 is not carried over. Nothing was deleted.
To keep it, restore the backup and run the old version. To go on, start with an empty database.', found;
  END IF;
END $$;
-- +goose StatementEnd

DROP TABLE oauth_account;

CREATE TABLE user_identity (
  user_id    uuid NOT NULL REFERENCES "user" (id) ON DELETE CASCADE,
  issuer     text NOT NULL,
  subject    text NOT NULL,
  email      text NOT NULL, -- what the provider has told at the last sign-in
  created_at timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (issuer, subject),
  -- A second subject with the address of the account may be another person.
  UNIQUE (user_id, issuer)
);

ALTER TABLE "user" ALTER COLUMN password DROP NOT NULL;
UPDATE "user" SET password = NULL WHERE password = '';

-- +goose Down
UPDATE "user" SET password = '' WHERE password IS NULL;
ALTER TABLE "user" ALTER COLUMN password SET NOT NULL;

DROP TABLE user_identity;

CREATE TABLE oauth_account (
  id               uuid DEFAULT gen_random_uuid(),
  user_id          uuid NOT NULL REFERENCES "user" (id) ON DELETE CASCADE,
  provider         varchar(50) NOT NULL,
  provider_user_id varchar(255) NOT NULL,
  created_at       timestamptz DEFAULT now(),
  updated_at       timestamptz DEFAULT now(),
  PRIMARY KEY (id)
);
CREATE UNIQUE INDEX oauth_account_on_provider_user_id ON oauth_account USING btree (provider, provider_user_id);
CREATE INDEX oauth_account_on_user_id ON oauth_account USING btree (user_id);
