-- The schema of Firmisto, by domain. A later change of it is a new migration next to this file.

-- +goose Up

-- +goose StatementBegin
CREATE FUNCTION set_updated_at() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
  NEW.updated_at = now();
  RETURN NEW;
END;
$$;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE FUNCTION refuse_change() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
  RAISE EXCEPTION '%', TG_ARGV[0];
END;
$$;
-- +goose StatementEnd

------------------------------------------------------------------------------------------------
-- Server
------------------------------------------------------------------------------------------------

-- Settings of the whole server, one row for a subject.
CREATE TABLE setting (
  key        varchar(255) PRIMARY KEY,
  value      jsonb NOT NULL DEFAULT '{}',
  created_at timestamptz DEFAULT now(),
  updated_at timestamptz DEFAULT now()
);
CREATE TRIGGER tg_updated_at BEFORE UPDATE ON setting FOR EACH ROW EXECUTE FUNCTION set_updated_at();

------------------------------------------------------------------------------------------------
-- People and organizations
------------------------------------------------------------------------------------------------

CREATE TABLE "user" (
  id               uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  email            varchar(255) NOT NULL,
  first_name       varchar(255),
  last_name        varchar(255),
  preferred_locale varchar(10),
  role             integer NOT NULL DEFAULT 1,
  password         varchar(255), -- NULL: signs in through the provider only
  email_verified   boolean NOT NULL DEFAULT false,
  otp_enabled      boolean NOT NULL DEFAULT false,
  otp_secret       text NOT NULL DEFAULT '',
  otp_last_step    bigint, -- a one-time code works once
  sign_in_ips      inet[] NOT NULL DEFAULT '{}', -- of the last two sign-ins, the newest first
  archived_at      timestamptz,
  created_at       timestamptz DEFAULT now(),
  updated_at       timestamptz DEFAULT now()
);
-- One account for an address, whatever the case of its letters.
CREATE UNIQUE INDEX user_email_idx ON "user" (lower((email)::text COLLATE "C"));
CREATE TRIGGER tg_updated_at BEFORE UPDATE ON "user" FOR EACH ROW EXECUTE FUNCTION set_updated_at();

CREATE TABLE organization (
  id               uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  name             varchar(255) NOT NULL,
  description      text,
  personal_user_id uuid UNIQUE REFERENCES "user" (id) ON DELETE SET NULL,
  timezone         varchar NOT NULL DEFAULT 'UTC',
  locale           varchar NOT NULL DEFAULT 'en',
  settings         jsonb NOT NULL DEFAULT '{}',
  archived_at      timestamptz,
  created_at       timestamptz NOT NULL DEFAULT now(),
  updated_at       timestamptz NOT NULL DEFAULT now()
);
CREATE TRIGGER tg_updated_at BEFORE UPDATE ON organization FOR EACH ROW EXECUTE FUNCTION set_updated_at();

-- The organization that the user has worked in last.
ALTER TABLE "user" ADD COLUMN last_organization_id uuid REFERENCES organization (id) ON DELETE SET NULL;

CREATE TABLE organization_member (
  id              uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  organization_id uuid NOT NULL REFERENCES organization (id) ON DELETE CASCADE,
  user_id         uuid NOT NULL REFERENCES "user" (id) ON DELETE CASCADE,
  role            varchar(20) NOT NULL DEFAULT 'member'
    CONSTRAINT organization_member_role_check CHECK (role IN ('owner', 'admin', 'member', 'viewer')),
  joined_at       timestamptz NOT NULL DEFAULT now(),
  updated_at      timestamptz NOT NULL DEFAULT now(),
  UNIQUE (organization_id, user_id)
);
CREATE INDEX organization_member_user_id_idx ON organization_member (user_id);
CREATE TRIGGER tg_updated_at BEFORE UPDATE ON organization_member FOR EACH ROW EXECUTE FUNCTION set_updated_at();

CREATE TABLE organization_invitation (
  id              uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  organization_id uuid NOT NULL REFERENCES organization (id) ON DELETE CASCADE,
  email           varchar(255) NOT NULL,
  role            varchar(20) NOT NULL DEFAULT 'member'
    CONSTRAINT organization_invitation_role_check CHECK (role IN ('owner', 'admin', 'member', 'viewer')),
  token_hash      varchar(64) NOT NULL UNIQUE,
  invited_by_id   uuid NOT NULL REFERENCES "user" (id) ON DELETE CASCADE,
  expires_at      timestamptz NOT NULL,
  accepted_at     timestamptz,
  created_at      timestamptz NOT NULL DEFAULT now(),
  UNIQUE (organization_id, email)
);

------------------------------------------------------------------------------------------------
-- Sign-in
------------------------------------------------------------------------------------------------

CREATE TABLE session (
  id              uuid PRIMARY KEY,
  user_id         uuid NOT NULL REFERENCES "user" (id) ON DELETE CASCADE,
  organization_id uuid REFERENCES organization (id) ON DELETE SET NULL,
  method          text NOT NULL CONSTRAINT session_method_check CHECK (method IN ('password', 'oidc')),
  refresh_hash    text NOT NULL,
  previous_hash   text,
  user_agent      text NOT NULL DEFAULT '',
  ip              inet,
  created_at      timestamptz NOT NULL DEFAULT now(),
  last_seen_at    timestamptz NOT NULL DEFAULT now(),
  expires_at      timestamptz NOT NULL,
  revoked_at      timestamptz
);
CREATE INDEX session_user_id_idx ON session (user_id);

CREATE TABLE password_reset_token (
  id         uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  user_id    uuid NOT NULL REFERENCES "user" (id) ON DELETE CASCADE,
  token      varchar(255) NOT NULL, -- the hash of it
  expires_at timestamptz NOT NULL,
  used_at    timestamptz,
  created_at timestamptz DEFAULT now()
);
CREATE UNIQUE INDEX password_reset_token_token_idx ON password_reset_token (token);
CREATE INDEX password_reset_token_user_id_idx ON password_reset_token (user_id);

CREATE TABLE email_verification_token (
  id         uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  user_id    uuid NOT NULL REFERENCES "user" (id) ON DELETE CASCADE,
  token      varchar(255) NOT NULL, -- the hash of it
  new_email  varchar(255), -- set for a change of the address
  expires_at timestamptz NOT NULL,
  used_at    timestamptz,
  created_at timestamptz DEFAULT now()
);
CREATE UNIQUE INDEX email_verification_token_token_idx ON email_verification_token (token);
CREATE INDEX email_verification_token_user_id_idx ON email_verification_token (user_id);
-- A user has one change of the address under way.
CREATE UNIQUE INDEX email_verification_token_change_idx ON email_verification_token (user_id)
  WHERE new_email IS NOT NULL;

CREATE TABLE recovery_code (
  user_id   uuid NOT NULL REFERENCES "user" (id) ON DELETE CASCADE,
  code_hash text NOT NULL,
  used_at   timestamptz,
  PRIMARY KEY (user_id, code_hash)
);

CREATE TABLE user_identity (
  user_id    uuid NOT NULL REFERENCES "user" (id) ON DELETE CASCADE,
  issuer     text NOT NULL,
  subject    text NOT NULL,
  email      text NOT NULL,
  created_at timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (issuer, subject),
  UNIQUE (user_id, issuer)
);

CREATE TABLE api_key (
  id              uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  organization_id uuid NOT NULL REFERENCES organization (id) ON DELETE CASCADE,
  name            varchar(100) NOT NULL,
  key_hash        varchar(255) NOT NULL,
  hint            text NOT NULL DEFAULT '',
  role            text NOT NULL DEFAULT 'viewer'
    CONSTRAINT api_key_role_check CHECK (role IN ('viewer', 'member', 'admin')),
  enabled         boolean NOT NULL DEFAULT true,
  last_used_at    timestamptz,
  expires_at      timestamptz,
  created_at      timestamptz DEFAULT now(),
  updated_at      timestamptz DEFAULT now()
);
CREATE UNIQUE INDEX api_key_key_hash_idx ON api_key (key_hash);
CREATE INDEX api_key_organization_id_idx ON api_key (organization_id);

------------------------------------------------------------------------------------------------
-- Templates
------------------------------------------------------------------------------------------------

CREATE TABLE template_folder (
  id              uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  organization_id uuid NOT NULL REFERENCES organization (id),
  name            varchar(255) NOT NULL,
  created_at      timestamptz DEFAULT now(),
  updated_at      timestamptz DEFAULT now(),
  UNIQUE (id, organization_id) -- for the foreign key of template
);
CREATE INDEX template_folder_organization_id_idx ON template_folder (organization_id);
CREATE TRIGGER tg_updated_at BEFORE UPDATE ON template_folder FOR EACH ROW EXECUTE FUNCTION set_updated_at();

CREATE TABLE template (
  id              uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  organization_id uuid NOT NULL REFERENCES organization (id),
  folder_id       uuid,
  name            varchar(255) NOT NULL,
  category        varchar(100),
  content         jsonb NOT NULL DEFAULT '{"version": 1}', -- the form, see internal/docform
  revision        bigint NOT NULL DEFAULT 1, -- of the content
  archived_at     timestamptz,
  created_at      timestamptz DEFAULT now(),
  updated_at      timestamptz DEFAULT now(),
  -- A template stands only in a folder of its own organization.
  CONSTRAINT template_folder_id_fkey FOREIGN KEY (folder_id, organization_id)
    REFERENCES template_folder (id, organization_id) ON DELETE SET NULL (folder_id)
);
CREATE INDEX template_organization_id_idx ON template (organization_id);
CREATE INDEX template_folder_id_idx ON template (folder_id);
CREATE INDEX template_category_idx ON template (category);
CREATE TRIGGER tg_updated_at BEFORE UPDATE ON template FOR EACH ROW EXECUTE FUNCTION set_updated_at();

CREATE TABLE template_favorite (
  template_id uuid NOT NULL REFERENCES template (id) ON DELETE CASCADE,
  user_id     uuid NOT NULL REFERENCES "user" (id) ON DELETE CASCADE,
  created_at  timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (template_id, user_id)
);
CREATE INDEX template_favorite_user_id_idx ON template_favorite (user_id);

------------------------------------------------------------------------------------------------
-- Documents and signing
------------------------------------------------------------------------------------------------

-- The stored files. Their bytes are in the file store, on disk or in S3.
CREATE TABLE file (
  id              uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  organization_id uuid NOT NULL REFERENCES organization (id) ON DELETE RESTRICT,
  kind            text NOT NULL CONSTRAINT file_kind_check CHECK
    (kind IN ('source', 'page', 'preview', 'thumb', 'signed', 'brand', 'attachment', 'export')),
  parent_id       uuid REFERENCES file (id) ON DELETE CASCADE, -- the page of a preview, and so on
  name            text NOT NULL DEFAULT '',
  backend         text NOT NULL CONSTRAINT file_backend_check CHECK (backend IN ('local', 's3')),
  storage_key     text NOT NULL,
  sha256          bytea NOT NULL,
  size            bigint NOT NULL,
  mime            text NOT NULL,
  width           double precision NOT NULL DEFAULT 0,
  height          double precision NOT NULL DEFAULT 0,
  field_id        text NOT NULL DEFAULT '', -- the field that an attachment of a signer answers
  created_at      timestamptz NOT NULL DEFAULT now(),
  UNIQUE (backend, storage_key)
);
CREATE INDEX file_organization_id_kind_idx ON file (organization_id, kind);
CREATE INDEX file_parent_id_idx ON file (parent_id);
CREATE INDEX file_signed_sha256_idx ON file (sha256) WHERE kind = 'signed';

CREATE TABLE document (
  id              uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  organization_id uuid NOT NULL REFERENCES organization (id) ON DELETE RESTRICT,
  template_id     uuid REFERENCES template (id) ON DELETE SET NULL,
  created_by      uuid REFERENCES "user" (id) ON DELETE SET NULL,
  title           text NOT NULL,
  message         text NOT NULL DEFAULT '',
  locale          text NOT NULL,
  status          text NOT NULL DEFAULT 'draft' CONSTRAINT document_status_check CHECK
    (status IN ('draft', 'sent', 'completed', 'declined', 'expired', 'voided')),
  -- The form as it was sent, and its hash. json keeps the bytes as they are.
  snapshot        json,
  snapshot_sha256 bytea,
  file_id         uuid REFERENCES file (id) ON DELETE RESTRICT, -- the signed PDF
  reminder_days   integer[] NOT NULL DEFAULT '{}',
  external_id     text NOT NULL DEFAULT '',
  metadata        jsonb,
  expires_at      timestamptz,
  sent_at         timestamptz,
  finished_at     timestamptz,
  created_at      timestamptz NOT NULL DEFAULT now(),
  updated_at      timestamptz NOT NULL DEFAULT now(),
  CONSTRAINT document_has_snapshot CHECK
    (status IN ('draft', 'voided') OR (snapshot IS NOT NULL AND snapshot_sha256 IS NOT NULL))
);
CREATE INDEX document_organization_id_created_at_idx ON document (organization_id, created_at DESC, id);
CREATE INDEX document_organization_id_status_idx ON document (organization_id, status, created_at DESC);
CREATE INDEX document_template_id_idx ON document (template_id);
CREATE INDEX document_created_by_idx ON document (created_by);
CREATE INDEX document_file_id_idx ON document (file_id);
CREATE TRIGGER tg_updated_at BEFORE UPDATE ON document FOR EACH ROW EXECUTE FUNCTION set_updated_at();
CREATE TRIGGER tg_frozen BEFORE UPDATE ON document FOR EACH ROW
  WHEN (OLD.status <> 'draft' AND (NEW.status = 'draft'
    OR NEW.snapshot::text IS DISTINCT FROM OLD.snapshot::text
    OR NEW.snapshot_sha256 IS DISTINCT FROM OLD.snapshot_sha256
    OR NEW.organization_id <> OLD.organization_id))
  EXECUTE FUNCTION refuse_change('The form and the organization of a document do not change after it was sent.');

CREATE TABLE signer (
  id             uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  document_id    uuid NOT NULL REFERENCES document (id) ON DELETE CASCADE,
  role_id        text NOT NULL, -- of the form
  position       integer NOT NULL CONSTRAINT signer_position_check CHECK (position > 0),
  name           text NOT NULL DEFAULT '',
  email          text NOT NULL DEFAULT '',
  phone          text NOT NULL DEFAULT '',
  status         text NOT NULL DEFAULT 'waiting' CONSTRAINT signer_status_check CHECK
    (status IN ('waiting', 'invited', 'opened', 'signed', 'declined')),
  delivery       text NOT NULL CONSTRAINT signer_delivery_check CHECK (delivery IN ('email', 'link')),
  token_version  integer NOT NULL DEFAULT 1,
  token_hash     bytea UNIQUE,
  "values"       json,
  values_sha256  bytea,
  consent        json,
  ip             text NOT NULL DEFAULT '',
  user_agent     text NOT NULL DEFAULT '',
  location       text NOT NULL DEFAULT '',
  invited_at     timestamptz,
  opened_at      timestamptz,
  signed_at      timestamptz,
  declined_at    timestamptz,
  decline_reason text NOT NULL DEFAULT '',
  UNIQUE (document_id, role_id)
);

-- A signer has one attachment for a field.
ALTER TABLE file ADD COLUMN signer_id uuid REFERENCES signer (id) ON DELETE CASCADE;
CREATE UNIQUE INDEX file_signer_id_field_id_idx ON file (signer_id, field_id) WHERE signer_id IS NOT NULL;

-- The journal of a document, a chain of hashes.
CREATE TABLE document_event (
  document_id     uuid NOT NULL REFERENCES document (id) ON DELETE RESTRICT,
  seq             integer NOT NULL,
  organization_id uuid NOT NULL,
  type            text NOT NULL,
  signer_id       uuid,
  at              timestamptz NOT NULL,
  body            json NOT NULL,
  prev_hash       bytea NOT NULL,
  hash            bytea NOT NULL,
  PRIMARY KEY (document_id, seq)
);
CREATE INDEX document_event_organization_id_at_idx ON document_event (organization_id, at DESC, document_id, seq);
CREATE TRIGGER tg_immutable BEFORE UPDATE OR DELETE ON document_event FOR EACH ROW
  EXECUTE FUNCTION refuse_change('The journal of a document does not change. Add an event instead.');

------------------------------------------------------------------------------------------------
-- Seals and verification
------------------------------------------------------------------------------------------------

CREATE TABLE signing_key (
  id              uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  organization_id uuid NOT NULL REFERENCES organization (id) ON DELETE RESTRICT,
  kind            text NOT NULL CONSTRAINT signing_key_kind_check CHECK (kind IN ('generated', 'imported')),
  name            text NOT NULL DEFAULT '',
  cert_der        bytea NOT NULL,
  chain_der       bytea[] NOT NULL DEFAULT '{}',
  private_key     text NOT NULL, -- encrypted
  fingerprint     text NOT NULL,
  not_before      timestamptz NOT NULL,
  not_after       timestamptz NOT NULL,
  active          boolean NOT NULL DEFAULT false,
  created_by      uuid REFERENCES "user" (id) ON DELETE SET NULL,
  created_at      timestamptz NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX signing_key_one_active ON signing_key (organization_id) WHERE active;
CREATE INDEX signing_key_organization_id_created_at_idx ON signing_key (organization_id, created_at DESC);
CREATE INDEX signing_key_fingerprint_idx ON signing_key (fingerprint);
CREATE INDEX signing_key_created_by_idx ON signing_key (created_by);

-- The authorities that the verification of signatures trusts.
CREATE TABLE trust_list (
  list       varchar(10) NOT NULL,
  name       varchar NOT NULL,
  der        bytea NOT NULL,
  created_at timestamptz DEFAULT now()
);

------------------------------------------------------------------------------------------------
-- Messages and background work
------------------------------------------------------------------------------------------------

-- The mail texts that an organization has written itself.
CREATE TABLE email_template (
  organization_id uuid NOT NULL REFERENCES organization (id) ON DELETE CASCADE,
  name            varchar(100) NOT NULL,
  locale          varchar(10) NOT NULL DEFAULT 'en',
  subject         varchar(255),
  content         text NOT NULL,
  created_at      timestamptz DEFAULT now(),
  updated_at      timestamptz DEFAULT now(),
  PRIMARY KEY (organization_id, name, locale)
);

CREATE TABLE brand (
  id              uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  organization_id uuid NOT NULL UNIQUE REFERENCES organization (id) ON DELETE CASCADE,
  name            text NOT NULL DEFAULT '',
  logo_file_id    uuid REFERENCES file (id) ON DELETE SET NULL,
  color           text NOT NULL DEFAULT ''
    CONSTRAINT brand_color_check CHECK (color = '' OR color ~ '^#[0-9a-f]{6}$'),
  sender_name     text NOT NULL DEFAULT '',
  reply_to        text NOT NULL DEFAULT '',
  email_footer    text NOT NULL DEFAULT '',
  created_at      timestamptz NOT NULL DEFAULT now(),
  updated_at      timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX brand_logo_file_id_idx ON brand (logo_file_id);
CREATE TRIGGER tg_updated_at BEFORE UPDATE ON brand FOR EACH ROW EXECUTE FUNCTION set_updated_at();

CREATE TABLE webhook (
  id                    uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  organization_id       uuid NOT NULL REFERENCES organization (id) ON DELETE CASCADE,
  url                   varchar(1000) NOT NULL,
  events                jsonb NOT NULL DEFAULT '[]',
  secret                text NOT NULL, -- encrypted, as previous_secret
  previous_secret       text NOT NULL DEFAULT '',
  previous_secret_until timestamptz,
  enabled               boolean NOT NULL DEFAULT true,
  disabled_reason       text NOT NULL DEFAULT ''
    CONSTRAINT webhook_disabled_reason_check CHECK (disabled_reason IN ('', 'gone', 'failing')),
  failure_count         integer DEFAULT 0,
  last_triggered_at     timestamptz,
  created_at            timestamptz DEFAULT now(),
  updated_at            timestamptz DEFAULT now()
);
CREATE INDEX webhook_organization_id_idx ON webhook (organization_id);

CREATE TABLE webhook_delivery (
  id              uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  organization_id uuid NOT NULL REFERENCES organization (id) ON DELETE CASCADE,
  webhook_id      uuid NOT NULL REFERENCES webhook (id) ON DELETE CASCADE,
  event_id        text NOT NULL,
  event_type      text NOT NULL,
  payload         text NOT NULL,
  state           text NOT NULL DEFAULT 'pending'
    CONSTRAINT webhook_delivery_state_check CHECK (state IN ('pending', 'delivered', 'failed')),
  tries           integer NOT NULL DEFAULT 0,
  attempts        jsonb NOT NULL DEFAULT '[]',
  next_attempt_at timestamptz,
  delivered_at    timestamptz,
  created_at      timestamptz NOT NULL DEFAULT now(),
  UNIQUE (webhook_id, event_id)
);
CREATE INDEX webhook_delivery_webhook_id_created_at_idx ON webhook_delivery (webhook_id, created_at DESC, id);
CREATE INDEX webhook_delivery_created_at_idx ON webhook_delivery (created_at);

CREATE TABLE job (
  id           uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  kind         text NOT NULL,
  payload      jsonb NOT NULL,
  dedup_key    text,
  status       text NOT NULL DEFAULT 'queued'
    CONSTRAINT job_status_check CHECK (status IN ('queued', 'running', 'done', 'dead')),
  attempts     integer NOT NULL DEFAULT 0,
  run_at       timestamptz NOT NULL,
  locked_until timestamptz,
  last_error   text,
  created_at   timestamptz NOT NULL DEFAULT now(),
  finished_at  timestamptz
);
CREATE UNIQUE INDEX job_kind_dedup_key_idx ON job (kind, dedup_key) WHERE dedup_key IS NOT NULL;
CREATE INDEX job_run_at_idx ON job (run_at) WHERE status IN ('queued', 'running');
CREATE INDEX job_status_finished_at_idx ON job (status, finished_at) WHERE status IN ('done', 'dead');

CREATE TABLE idempotency_key (
  organization_id uuid NOT NULL REFERENCES organization (id) ON DELETE CASCADE,
  key             text NOT NULL,
  request_hash    bytea NOT NULL,
  resource_id     uuid NOT NULL,
  state           text NOT NULL DEFAULT 'running'
    CONSTRAINT idempotency_key_state_check CHECK (state IN ('running', 'done')),
  status_code     integer,
  response_enc    text, -- the answer, encrypted
  locked_until    timestamptz NOT NULL,
  created_at      timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (organization_id, key)
);
CREATE INDEX idempotency_key_created_at_idx ON idempotency_key (created_at);

------------------------------------------------------------------------------------------------
-- Batches and exports
------------------------------------------------------------------------------------------------

CREATE TABLE batch (
  id              uuid PRIMARY KEY,
  organization_id uuid NOT NULL REFERENCES organization (id) ON DELETE CASCADE,
  template_id     uuid REFERENCES template (id) ON DELETE SET NULL,
  created_by      uuid REFERENCES "user" (id) ON DELETE SET NULL,
  file_name       text NOT NULL,
  delimiter       text NOT NULL,
  columns         jsonb NOT NULL,
  mapping         jsonb NOT NULL DEFAULT '{}',
  options         jsonb NOT NULL DEFAULT '{}',
  form            json,
  state           text NOT NULL DEFAULT 'draft'
    CONSTRAINT batch_state_check CHECK (state IN ('draft', 'checked', 'running', 'cancelled')),
  total           integer NOT NULL,
  started_by      uuid REFERENCES "user" (id) ON DELETE SET NULL,
  started_key_id  text NOT NULL DEFAULT '',
  started_ip      text NOT NULL DEFAULT '',
  started_agent   text NOT NULL DEFAULT '',
  created_at      timestamptz NOT NULL DEFAULT now(),
  ended_at        timestamptz,
  erased_at       timestamptz
);
CREATE INDEX batch_organization_id_created_at_idx ON batch (organization_id, created_at DESC, id);
CREATE UNIQUE INDEX batch_one_running ON batch (organization_id) WHERE state = 'running' AND ended_at IS NULL;

CREATE TABLE batch_row (
  batch_id    uuid NOT NULL REFERENCES batch (id) ON DELETE CASCADE,
  row_no      integer NOT NULL,
  data        jsonb NOT NULL,
  state       text NOT NULL DEFAULT 'new' CONSTRAINT batch_row_state_check CHECK
    (state IN ('new', 'ready', 'invalid', 'sent', 'failed', 'cancelled')),
  document_id uuid NOT NULL DEFAULT gen_random_uuid(), -- the id that the document of the row gets
  errors      jsonb NOT NULL DEFAULT '[]',
  PRIMARY KEY (batch_id, row_no)
);

CREATE TABLE export (
  id              uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  organization_id uuid NOT NULL REFERENCES organization (id) ON DELETE CASCADE,
  requested_by    uuid REFERENCES "user" (id) ON DELETE SET NULL,
  filter          jsonb NOT NULL,
  state           text NOT NULL DEFAULT 'pending' CONSTRAINT export_state_check CHECK
    (state IN ('pending', 'running', 'ready', 'failed', 'expired')),
  done            integer NOT NULL DEFAULT 0,
  total           integer NOT NULL DEFAULT 0,
  file_id         uuid REFERENCES file (id) ON DELETE RESTRICT,
  error           text NOT NULL DEFAULT '',
  expires_at      timestamptz,
  created_at      timestamptz NOT NULL DEFAULT now(),
  finished_at     timestamptz,
  CONSTRAINT export_has_file CHECK (state <> 'ready' OR (file_id IS NOT NULL AND expires_at IS NOT NULL))
);
CREATE INDEX export_organization_id_created_at_idx ON export (organization_id, created_at DESC, id);
CREATE INDEX export_file_id_idx ON export (file_id);
CREATE UNIQUE INDEX export_one_at_a_time ON export (organization_id) WHERE state IN ('pending', 'running');

------------------------------------------------------------------------------------------------
-- Settings of a new server
------------------------------------------------------------------------------------------------

INSERT INTO setting (key, value) VALUES
  ('smtp', '{"provider": "smtp", "from_name": "Firmisto", "from_email": "", "smtp_host": "", "smtp_user": "", "smtp_pass": ""}'),
  ('sms', '{"twilio_enabled": false, "twilio_account_sid": "", "twilio_auth_token": "", "twilio_from_number": ""}'),
  ('storage', '{"provider": "local"}'),
  ('geolocation', '{}');

-- +goose Down
DROP TABLE export, batch_row, batch, idempotency_key, job, webhook_delivery, webhook, brand, email_template,
  trust_list, signing_key, document_event, signer, document, file, template_favorite, template, template_folder,
  api_key, user_identity, recovery_code, email_verification_token, password_reset_token, session,
  organization_invitation, organization_member, organization, "user", setting CASCADE;
DROP FUNCTION set_updated_at(), refuse_change();
