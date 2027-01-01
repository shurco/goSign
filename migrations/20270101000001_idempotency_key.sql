-- The Idempotency-Key of a request that creates something, so that a repeated request gets the
-- first answer. internal/queries/idempotency.go holds the queries.

-- +goose Up

CREATE TABLE idempotency_key (
  organization_id uuid NOT NULL REFERENCES organization(id) ON DELETE CASCADE,
  key text NOT NULL, -- chosen by the client
  request_hash bytea NOT NULL,
  resource_id uuid NOT NULL, -- chosen before the object is made, so that every attempt makes the same one
  state text NOT NULL DEFAULT 'running' CHECK (state IN ('running', 'done')),
  status_code int,
  response_enc text, -- encrypted: it can hold the links of signers
  locked_until timestamptz NOT NULL, -- a running request that is past it has died
  created_at timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (organization_id, key)
);
CREATE INDEX idempotency_key_on_created_at ON idempotency_key (created_at);

-- +goose Down

DROP TABLE idempotency_key;
