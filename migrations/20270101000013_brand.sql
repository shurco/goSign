-- The brand of an organization gets its own columns in the place of brand.settings. The logo is a file of
-- the kind "brand", see internal/brand. The two tables of the old branding, which nothing has filled, go.

-- +goose Up

-- The guard of 20261230000002_drop_submission. The old settings are not translated.
-- +goose StatementBegin
DO $$
DECLARE
  guard record;
  found bigint;
BEGIN
  FOR guard IN SELECT * FROM (VALUES
    ('brand', $q$settings <> '{}'$q$),
    ('branding_asset', 'true'),
    ('custom_domain', 'true')
  ) AS checks (name, condition)
  LOOP
    EXECUTE format('LOCK TABLE %I IN ACCESS EXCLUSIVE MODE', guard.name);
    EXECUTE format('SELECT count(*) FROM %I WHERE %s', guard.name, guard.condition) INTO found;
    IF found > 0 THEN
      RAISE EXCEPTION '% has % rows. Data of versions before 1.0 is not carried over. Nothing was deleted.
To keep it, restore the backup and run the old version. To go on, start with an empty database.', guard.name, found;
    END IF;
  END LOOP;
END $$;
-- +goose StatementEnd

DROP TABLE branding_asset;
DROP TABLE custom_domain;

-- An empty text means that the organization has not set the value.
ALTER TABLE brand
  DROP COLUMN settings,
  ADD COLUMN name text NOT NULL DEFAULT '',
  ADD COLUMN logo_file_id uuid REFERENCES file(id) ON DELETE SET NULL,
  ADD COLUMN color text NOT NULL DEFAULT '' CHECK (color = '' OR color ~ '^#[0-9a-f]{6}$'),
  ADD COLUMN sender_name text NOT NULL DEFAULT '',
  ADD COLUMN reply_to text NOT NULL DEFAULT '',
  ADD COLUMN email_footer text NOT NULL DEFAULT '';
CREATE INDEX brand_on_logo_file_id ON brand (logo_file_id);

-- +goose Down

-- The structure only. The brands come back from a backup; the bytes of the logos stay in the storage.
ALTER TABLE brand
  DROP COLUMN name,
  DROP COLUMN logo_file_id,
  DROP COLUMN color,
  DROP COLUMN sender_name,
  DROP COLUMN reply_to,
  DROP COLUMN email_footer,
  ADD COLUMN settings jsonb NOT NULL DEFAULT '{}'::jsonb;
DELETE FROM file WHERE kind = 'brand';

CREATE TABLE branding_asset (
  id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  organization_id uuid NOT NULL CONSTRAINT branding_asset_organization_id_fkey REFERENCES organization(id) ON DELETE CASCADE,
  type varchar(50) NOT NULL,
  file_path varchar(255) NOT NULL,
  mime_type varchar(100) NOT NULL,
  created_at timestamptz DEFAULT now(),
  updated_at timestamptz DEFAULT now()
);
CREATE INDEX idx_branding_asset_organization ON branding_asset (organization_id);

CREATE TABLE custom_domain (
  id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  organization_id uuid NOT NULL CONSTRAINT custom_domain_organization_id_fkey REFERENCES organization(id) ON DELETE CASCADE,
  domain varchar(255) NOT NULL UNIQUE,
  verified boolean DEFAULT false,
  verification_token varchar(255),
  ssl_enabled boolean DEFAULT false,
  created_at timestamptz DEFAULT now(),
  verified_at timestamptz,
  CONSTRAINT valid_domain CHECK (domain ~* '^[a-z0-9][a-z0-9-]*[a-z0-9]\.[a-z]{2,}$')
);
CREATE INDEX idx_custom_domain_organization ON custom_domain (organization_id);
CREATE UNIQUE INDEX idx_custom_domain_domain ON custom_domain (domain);
