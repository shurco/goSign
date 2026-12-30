-- Documents live in document, signer and document_event since the migration before this one. The old
-- tables go. Data of versions before 1.0 is not carried over, see the README.

-- +goose Up

-- The guard: data of people is never deleted silently. A migration that drops a table or a column
-- with such data copies this block and has its own checks. A check is a table, a condition for the
-- rows that would be lost, and what a person can do about them. The lock stays until the end of the transaction, so that no row comes
-- after the count.
-- +goose StatementBegin
DO $$
DECLARE
  guard record;
  found bigint;
BEGIN
  FOR guard IN SELECT * FROM (VALUES
    ('submission', 'true', 'To keep it, restore the backup and run the old version. To go on, start with an empty database.'),
    ('event', 'true', 'To keep it, restore the backup and run the old version. To go on, start with an empty database.'),
    -- Events have new names, so a webhook that waits for an old one would never hear anything.
    ('webhook', 'jsonb_path_exists(events, ''$[*] ? (@ starts with "submission." || @ starts with "submitter.")'')',
      'These webhooks wait for events that nothing sends any more. The README shows under "Documents of earlier versions" how to delete only them.')
  ) AS checks (name, condition, advice)
  LOOP
    EXECUTE format('LOCK TABLE %I IN ACCESS EXCLUSIVE MODE', guard.name);
    EXECUTE format('SELECT count(*) FROM %I WHERE %s', guard.name, guard.condition) INTO found;
    IF found > 0 THEN
      RAISE EXCEPTION '% has % rows. Data of versions before 1.0 is not carried over. Nothing was deleted.
%', guard.name, found, guard.advice;
    END IF;
  END LOOP;
END $$;
-- +goose StatementEnd

DROP TABLE submitter; -- each of its rows needs one in submission
DROP TABLE submission;
DROP TABLE event;

-- +goose Down

-- The structure only. The migrations before this one need it on their way back.
CREATE TABLE submission (
  id uuid DEFAULT gen_random_uuid(),
  template_id uuid NOT NULL,
  created_by_user_id uuid,
  slug varchar NOT NULL,
  source varchar NOT NULL,
  submitters_order varchar NOT NULL,
  preferences jsonb NOT NULL DEFAULT '{}'::jsonb,
  archived_at timestamp DEFAULT NULL,
  created_at timestamp DEFAULT NOW(),
  updated_at timestamp DEFAULT NOW(),
  locale varchar(10),
  organization_id uuid NOT NULL REFERENCES organization(id),
  FOREIGN KEY (created_by_user_id) REFERENCES "user"(id),
  FOREIGN KEY (template_id) REFERENCES template(id),
  PRIMARY KEY (id)
);
CREATE INDEX submission_on_template_id ON submission (template_id);
CREATE UNIQUE INDEX submission_on_slug ON submission (slug);
CREATE INDEX submission_on_created_by_user_id ON submission (created_by_user_id);
CREATE INDEX idx_submission_locale ON submission (locale);
CREATE INDEX submission_on_organization_id ON submission (organization_id);
CREATE TRIGGER tg_updated_at BEFORE UPDATE ON submission FOR EACH ROW EXECUTE FUNCTION fn_updated_at();

CREATE TABLE submitter (
  id uuid DEFAULT gen_random_uuid(),
  submission_id uuid NOT NULL,
  name varchar,
  email varchar(255),
  phone varchar,
  slug varchar(255) NOT NULL,
  "values" jsonb NOT NULL DEFAULT '{}'::jsonb,
  ua varchar,
  ip inet,
  application_key varchar,
  preferences jsonb NOT NULL DEFAULT '{}'::jsonb,
  sented_at timestamp,
  opened_at timestamp,
  completed_at timestamp,
  created_at timestamp DEFAULT NOW(),
  updated_at timestamp DEFAULT NOW(),
  status varchar(20) NOT NULL DEFAULT 'pending',
  declined_at timestamp DEFAULT NULL,
  metadata jsonb NOT NULL DEFAULT '{}'::jsonb,
  FOREIGN KEY (submission_id) REFERENCES submission(id),
  PRIMARY KEY (id)
);
CREATE INDEX submitter_on_submission_id ON submitter (submission_id);
CREATE UNIQUE INDEX submitter_on_slug ON submitter (slug);
CREATE INDEX submitter_on_email ON submitter (email);
CREATE INDEX submitter_on_status ON submitter (status);
CREATE TRIGGER tg_updated_at BEFORE UPDATE ON submitter FOR EACH ROW EXECUTE FUNCTION fn_updated_at();

CREATE TABLE event (
  id uuid DEFAULT gen_random_uuid(),
  type varchar(100) NOT NULL,
  actor_id uuid,
  resource_type varchar(50) NOT NULL,
  resource_id uuid NOT NULL,
  metadata_json jsonb NOT NULL DEFAULT '{}'::jsonb,
  ip inet,
  created_at timestamp DEFAULT NOW(),
  PRIMARY KEY (id)
);
CREATE INDEX event_on_type ON event (type);
CREATE INDEX event_on_resource ON event (resource_type, resource_id);
CREATE INDEX event_on_created_at ON event (created_at DESC);
