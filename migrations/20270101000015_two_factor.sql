-- 2FA moves to the server: the secret is an encrypted text, otp_last_step keeps a code from being used
-- twice, and recovery codes stand in for a lost phone. E-mail addresses of users are stored in lower
-- case; that two users cannot differ only in the case is already the index user_on_lower_email.

-- +goose Up

-- The guard of 20261230000002_drop_submission. A 2FA of the old format is not carried over.
-- +goose StatementBegin
DO $$
DECLARE
  found bigint;
BEGIN
  LOCK TABLE "user" IN ACCESS EXCLUSIVE MODE;
  SELECT count(*) INTO found FROM "user" WHERE otp_enabled;
  IF found > 0 THEN
    RAISE EXCEPTION 'user has % rows. Data of versions before 1.0 is not carried over. Nothing was deleted.
To keep it, restore the backup and run the old version. To go on, start with an empty database.', found;
  END IF;
END $$;
-- +goose StatementEnd

UPDATE "user" SET email = lower(email COLLATE "C") WHERE email <> lower(email COLLATE "C");

ALTER TABLE "user"
  DROP COLUMN otp_secret,
  DROP COLUMN consumed_timestep,
  ADD COLUMN otp_secret text NOT NULL DEFAULT '', -- encrypted, empty without 2FA
  ADD COLUMN otp_last_step bigint;                -- the 30 second step of the last code that was taken

-- The database keeps a keyed hash of each code, never the code.
CREATE TABLE recovery_code (
  user_id   uuid NOT NULL REFERENCES "user" (id) ON DELETE CASCADE,
  code_hash text NOT NULL,
  used_at   timestamptz,
  PRIMARY KEY (user_id, code_hash)
);

-- +goose Down
DROP TABLE recovery_code;
ALTER TABLE "user"
  DROP COLUMN otp_last_step,
  ADD COLUMN consumed_timestep integer DEFAULT NULL,
  ALTER COLUMN otp_secret DROP DEFAULT,
  ALTER COLUMN otp_secret TYPE jsonb USING CASE WHEN otp_secret = '' THEN '{}'::jsonb ELSE jsonb_build_object('secret', otp_secret) END,
  ALTER COLUMN otp_secret SET DEFAULT '{}'::jsonb;
