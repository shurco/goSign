-- Documents, their signers and the journal of what happened to them. They take the place of
-- submission, submitter and event. internal/signing is the only code that writes here.

-- +goose Up

CREATE TABLE document (
  id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  organization_id uuid NOT NULL REFERENCES organization(id) ON DELETE RESTRICT,
  template_id uuid REFERENCES template(id) ON DELETE SET NULL,
  created_by uuid REFERENCES "user"(id) ON DELETE SET NULL, -- empty for an API key
  title text NOT NULL,
  message text NOT NULL DEFAULT '',
  locale text NOT NULL,
  status text NOT NULL DEFAULT 'draft' CHECK (status IN ('draft', 'sent', 'completed', 'declined', 'expired', 'voided')),
  snapshot json, -- the form. json and not jsonb: the hash is over the exact text
  snapshot_sha256 bytea,
  expires_at timestamptz,
  sent_at timestamptz,
  finished_at timestamptz,
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now(),
  CONSTRAINT document_has_snapshot CHECK (status IN ('draft', 'voided') OR snapshot IS NOT NULL AND snapshot_sha256 IS NOT NULL)
);
CREATE INDEX document_on_organization_status ON document (organization_id, status, created_at DESC);
CREATE INDEX document_on_organization_created_at ON document (organization_id, created_at DESC, id);
CREATE INDEX document_on_created_by ON document (created_by);
CREATE INDEX document_on_template_id ON document (template_id);

CREATE TABLE signer (
  id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  document_id uuid NOT NULL REFERENCES document(id) ON DELETE CASCADE,
  role_id text NOT NULL, -- the role in the snapshot
  position int NOT NULL CHECK (position > 0), -- signers with the same position sign at the same time
  name text NOT NULL DEFAULT '',
  email text NOT NULL DEFAULT '',
  phone text NOT NULL DEFAULT '',
  status text NOT NULL DEFAULT 'waiting' CHECK (status IN ('waiting', 'invited', 'opened', 'signed', 'declined')),
  delivery text NOT NULL CHECK (delivery IN ('email', 'link')),
  token_version int NOT NULL DEFAULT 1,
  token_hash bytea UNIQUE, -- SHA-256 of the token in the link. The token itself is never stored
  "values" json, -- the answers: a draft, and what was signed after that
  values_sha256 bytea,
  consent json,
  ip text NOT NULL DEFAULT '',
  user_agent text NOT NULL DEFAULT '',
  location text NOT NULL DEFAULT '',
  invited_at timestamptz,
  opened_at timestamptz,
  signed_at timestamptz,
  declined_at timestamptz,
  decline_reason text NOT NULL DEFAULT '',
  UNIQUE (document_id, role_id)
);
CREATE INDEX signer_on_email ON signer (lower(email));

-- Each event has the hash of the one before it, see internal/signing/chain.go.
CREATE TABLE document_event (
  document_id uuid NOT NULL REFERENCES document(id) ON DELETE RESTRICT,
  organization_id uuid NOT NULL, -- of the document, so that the feed of an organization needs one index
  seq int NOT NULL,
  type text NOT NULL,
  signer_id uuid, -- no foreign key: an event stays as it was written
  at timestamptz NOT NULL,
  body json NOT NULL, -- json and not jsonb: the hash is over the exact text
  prev_hash bytea NOT NULL,
  hash bytea NOT NULL,
  PRIMARY KEY (document_id, seq)
);
CREATE INDEX document_event_on_organization_at ON document_event (organization_id, at DESC, document_id, seq);

-- +goose StatementBegin
CREATE FUNCTION fn_refuse_change() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
  RAISE EXCEPTION '%', TG_ARGV[0];
END;
$$;
-- +goose StatementEnd

CREATE TRIGGER tg_updated_at BEFORE UPDATE ON document FOR EACH ROW EXECUTE FUNCTION fn_updated_at();
CREATE TRIGGER tg_frozen BEFORE UPDATE ON document FOR EACH ROW
  WHEN (OLD.status <> 'draft' AND (
    NEW.status = 'draft' -- a draft may change, so nothing goes back to it
    OR NEW.snapshot::text IS DISTINCT FROM OLD.snapshot::text
    OR NEW.snapshot_sha256 IS DISTINCT FROM OLD.snapshot_sha256
    OR NEW.organization_id <> OLD.organization_id
  ))
  EXECUTE FUNCTION fn_refuse_change('The form and the organization of a document do not change after it was sent.');
CREATE TRIGGER tg_immutable BEFORE UPDATE OR DELETE ON document_event FOR EACH ROW
  EXECUTE FUNCTION fn_refuse_change('The journal of a document does not change. Add an event instead.');

-- +goose Down

-- Documents of people would be lost, so Down stops if there are any.
LOCK TABLE document IN ACCESS EXCLUSIVE MODE;
-- +goose StatementBegin
DO $$
DECLARE
  found bigint;
BEGIN
  SELECT count(*) INTO found FROM document;
  IF found > 0 THEN
    RAISE EXCEPTION 'The table document has % row(s). The version before cannot keep them. This migration changed nothing.', found;
  END IF;
END $$;
-- +goose StatementEnd

DROP TABLE document_event;
DROP TABLE signer;
DROP TABLE document;
DROP FUNCTION fn_refuse_change();
