-- A session is one sign-in of a user. Its refresh token is in a cookie, and the database keeps only the
-- hash of it. The access token names the session, and every request reads it together with the rights of
-- the user, so a closed session stops at once. The counter "user".session_version, which ended all the
-- sessions of a user together, has no more use. The refresh tokens of the version before were in Redis and
-- are not carried over: everybody signs in once.

-- +goose Up
CREATE TABLE session (
  id              uuid PRIMARY KEY,
  user_id         uuid NOT NULL REFERENCES "user" (id) ON DELETE CASCADE,
  organization_id uuid REFERENCES organization (id) ON DELETE SET NULL, -- the one the session works in
  refresh_hash    text NOT NULL,
  previous_hash   text,                               -- of the refresh token before the last renewal
  user_agent      text NOT NULL DEFAULT '',
  ip              inet,
  method          text NOT NULL CHECK (method IN ('password', 'oidc')),
  created_at      timestamptz NOT NULL DEFAULT now(),
  last_seen_at    timestamptz NOT NULL DEFAULT now(), -- when the refresh token was renewed last
  expires_at      timestamptz NOT NULL,
  revoked_at      timestamptz
);
CREATE INDEX session_user_id ON session (user_id);

-- A change of email that an earlier change of the password has ended must stay ended.
UPDATE email_verification_token t SET used_at = now()
FROM "user" u
WHERE u.id = t.user_id AND t.new_email IS NOT NULL AND t.used_at IS NULL
  AND t.session_version IS DISTINCT FROM u.session_version;

ALTER TABLE email_verification_token DROP COLUMN session_version;
ALTER TABLE "user" DROP COLUMN session_version;

-- +goose Down
ALTER TABLE "user" ADD COLUMN session_version int NOT NULL DEFAULT 1;
ALTER TABLE email_verification_token ADD COLUMN session_version int;
DROP TABLE session;
