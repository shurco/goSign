-- The keys that seal the finished documents of an organization, and their certificates. The code is
-- in internal/sealing.

-- +goose Up

CREATE TABLE signing_key (
  id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  organization_id uuid NOT NULL REFERENCES organization(id) ON DELETE RESTRICT,
  kind text NOT NULL CHECK (kind IN ('generated', 'imported')),
  name text NOT NULL DEFAULT '',
  cert_der bytea NOT NULL,
  chain_der bytea[] NOT NULL DEFAULT '{}', -- the issuers of the certificate, without the root
  private_key text NOT NULL, -- PKCS#8, encrypted with FIRMISTO_SECRET_KEY
  fingerprint text NOT NULL, -- SHA-256 of the certificate in hex
  not_before timestamptz NOT NULL,
  not_after timestamptz NOT NULL,
  active boolean NOT NULL DEFAULT false,
  created_by uuid REFERENCES "user"(id) ON DELETE SET NULL, -- empty for a key that the first document made
  created_at timestamptz NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX signing_key_one_active ON signing_key (organization_id) WHERE active;
CREATE INDEX signing_key_on_organization_created_at ON signing_key (organization_id, created_at DESC);
CREATE INDEX signing_key_on_fingerprint ON signing_key (fingerprint); -- old keys stay: the verification asks for them
CREATE INDEX signing_key_on_created_by ON signing_key (created_by);

-- +goose Down

-- Keys cannot be made again, so Down stops if there are any.
LOCK TABLE signing_key IN ACCESS EXCLUSIVE MODE;
-- +goose StatementBegin
DO $$
DECLARE
  found bigint;
BEGIN
  SELECT count(*) INTO found FROM signing_key;
  IF found > 0 THEN
    RAISE EXCEPTION 'The table signing_key has % row(s). The version before cannot keep them. This migration changed nothing.', found;
  END IF;
END $$;
-- +goose StatementEnd

DROP TABLE signing_key;
