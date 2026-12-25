-- Makes the organization the tenant and removes the table "account".
--
-- An account becomes an organization with the same id, so its folders, webhooks and keys keep
-- their references. Every user gets a personal organization.
--
-- Before you run it: stop the server and the worker, and make a copy with pg_dump.
-- Both directions run in one transaction. An error leaves the database as it was.
-- A WARNING in the PostgreSQL log tells about every row that could not be moved.

-- +goose Up

LOCK TABLE account, "user", organization, organization_member, organization_invitation,
  template_folder, template, template_favorite, submission, webhook, api_key, branding_asset,
  custom_domain, email_template, setting IN ACCESS EXCLUSIVE MODE;

-- Moving a row is not an edit: keep updated_at, lists are sorted by it.
ALTER TABLE "user" DISABLE TRIGGER tg_updated_at;
ALTER TABLE template DISABLE TRIGGER tg_updated_at;
ALTER TABLE submission DISABLE TRIGGER tg_updated_at;
ALTER TABLE organization DISABLE TRIGGER update_organization_updated_at;
ALTER TABLE organization_member DISABLE TRIGGER update_organization_member_updated_at;

-- Step 0. An account and an organization with one id would become one tenant.
-- +goose StatementBegin
DO $$
DECLARE
  ids text;
BEGIN
  SELECT string_agg(id::text, ', ') INTO ids FROM account JOIN organization USING (id);
  IF ids IS NOT NULL THEN
    RAISE EXCEPTION 'An account and an organization have the same id: %. Nothing was changed. Give the organization another id and run the migration again.', ids;
  END IF;
END $$;
-- +goose StatementEnd

-- Step 1. Accounts become organizations. The legacy_* tables serve only the way back.
CREATE TABLE legacy_account (
  id uuid PRIMARY KEY,
  type varchar(20) NOT NULL
);
CREATE TABLE legacy_user_account (
  user_id uuid PRIMARY KEY,
  account_id uuid NOT NULL
);
INSERT INTO legacy_account SELECT id, type FROM account;
INSERT INTO legacy_user_account SELECT id, account_id FROM "user";

-- The owner of an account is its earliest user who is not archived, or the earliest one if all are.
CREATE TEMPORARY TABLE account_owner ON COMMIT DROP AS
SELECT DISTINCT ON (account_id) account_id, id AS user_id, email
FROM "user"
ORDER BY account_id, archived_at IS NOT NULL, created_at, id;

ALTER TABLE organization
  ADD COLUMN personal_user_id uuid UNIQUE REFERENCES "user"(id) ON DELETE SET NULL,
  ADD COLUMN timezone varchar NOT NULL DEFAULT 'UTC',
  ADD COLUMN locale varchar NOT NULL DEFAULT 'en',
  ADD COLUMN settings jsonb NOT NULL DEFAULT '{}'::jsonb,
  ADD COLUMN archived_at timestamptz,
  ALTER COLUMN owner_id DROP NOT NULL;

INSERT INTO organization (id, name, timezone, locale, settings, personal_user_id, created_at, updated_at)
SELECT a.id, left(COALESCE(NULLIF(btrim(a.name), ''), o.email, 'Organization'), 255), a.timezone, a.locale, a.settings,
  o.user_id, COALESCE(a.created_at, now()), COALESCE(a.updated_at, now())
FROM account a
LEFT JOIN account_owner o ON o.account_id = a.id;

-- +goose StatementBegin
DO $$
DECLARE
  n int;
BEGIN
  SELECT count(*) INTO n FROM account WHERE length(btrim(name)) > 255;
  IF n > 0 THEN
    RAISE WARNING 'tenant migration: % account name(s) cut to 255 characters', n;
  END IF;
END $$;
-- +goose StatementEnd

-- Step 3 (before step 2, while every member is still an account). A member account stands for
-- all of its users.
ALTER TABLE organization_member DROP CONSTRAINT fk_organization_member_user;

-- +goose StatementBegin
DO $$
DECLARE
  n int;
BEGIN
  DELETE FROM organization_member m
  WHERE NOT EXISTS (SELECT 1 FROM account_owner o WHERE o.account_id = m.user_id);
  GET DIAGNOSTICS n = ROW_COUNT;
  IF n > 0 THEN
    RAISE WARNING 'tenant migration: % membership(s) of accounts without users deleted', n;
  END IF;
END $$;
-- +goose StatementEnd

UPDATE organization_member m SET user_id = o.user_id FROM account_owner o WHERE o.account_id = m.user_id;

INSERT INTO organization_member (organization_id, user_id, role, joined_at, updated_at)
SELECT m.organization_id, u.id, m.role, m.joined_at, m.updated_at
FROM organization_member m
JOIN account_owner o ON o.user_id = m.user_id
JOIN "user" u ON u.account_id = o.account_id AND u.id <> o.user_id;

-- Step 4. The owner of an organization is a member with the role "owner".
INSERT INTO organization_member (organization_id, user_id, role, joined_at)
SELECT org.id, o.user_id, 'owner', org.created_at
FROM organization org
JOIN account_owner o ON o.account_id = org.owner_id
ON CONFLICT (organization_id, user_id) DO UPDATE SET role = 'owner';

-- +goose StatementBegin
DO $$
DECLARE
  ids text;
BEGIN
  SELECT string_agg(org.id::text, ', ') INTO ids
  FROM organization org
  WHERE org.owner_id IS NOT NULL
    AND NOT EXISTS (SELECT 1 FROM organization_member m WHERE m.organization_id = org.id AND m.role = 'owner');
  IF ids IS NOT NULL THEN
    RAISE WARNING 'tenant migration: organizations without an owner, their owner account has no users: %', ids;
  END IF;
END $$;
-- +goose StatementEnd

-- Step 2. People of the accounts: the owner, and the others as administrators. The others also
-- get a personal organization, but open the shared one.
ALTER TABLE "user"
  ADD COLUMN last_organization_id uuid REFERENCES organization(id) ON DELETE SET NULL,
  ADD COLUMN session_version int NOT NULL DEFAULT 1;

INSERT INTO organization_member (organization_id, user_id, role, joined_at)
SELECT u.account_id, u.id, CASE WHEN u.id = o.user_id THEN 'owner' ELSE 'admin' END, COALESCE(u.created_at, now())
FROM "user" u
JOIN account_owner o ON o.account_id = u.account_id;

UPDATE "user" u SET last_organization_id = u.account_id
WHERE NOT EXISTS (SELECT 1 FROM account_owner o WHERE o.user_id = u.id);

WITH personal AS (
  INSERT INTO organization (name, timezone, locale, personal_user_id, created_at)
  SELECT left(COALESCE(NULLIF(btrim(concat_ws(' ', u.first_name, u.last_name)), ''), u.email), 255),
    a.timezone, a.locale, u.id, COALESCE(u.created_at, now())
  FROM "user" u
  JOIN account a ON a.id = u.account_id
  WHERE u.last_organization_id IS NOT NULL
  RETURNING id, personal_user_id, created_at
)
INSERT INTO organization_member (organization_id, user_id, role, joined_at)
SELECT id, personal_user_id, 'owner', created_at FROM personal;

-- Step 5. Invitations: the inviter is a user, the database keeps only a hash of the token.
ALTER TABLE organization_invitation DROP CONSTRAINT fk_invitation_inviter;

-- +goose StatementBegin
DO $$
DECLARE
  n int;
BEGIN
  UPDATE organization_invitation i SET invited_by_id = COALESCE(
    (SELECT o.user_id FROM account_owner o WHERE o.account_id = i.invited_by_id),
    (SELECT m.user_id FROM organization_member m
     WHERE m.organization_id = i.organization_id AND m.role = 'owner'
     ORDER BY m.joined_at, m.id LIMIT 1),
    i.invited_by_id);
  DELETE FROM organization_invitation i WHERE NOT EXISTS (SELECT 1 FROM "user" u WHERE u.id = i.invited_by_id);
  GET DIAGNOSTICS n = ROW_COUNT;
  IF n > 0 THEN
    RAISE WARNING 'tenant migration: % invitation(s) without an inviter and an owner deleted', n;
  END IF;

  -- The new version keeps one invitation for an address, which is in lower case.
  DELETE FROM organization_invitation i USING organization_invitation newer
  WHERE newer.organization_id = i.organization_id AND lower(newer.email COLLATE "C") = lower(i.email COLLATE "C")
    AND (newer.created_at, newer.id) > (i.created_at, i.id);
  GET DIAGNOSTICS n = ROW_COUNT;
  IF n > 0 THEN
    RAISE WARNING 'tenant migration: % older invitation(s) to the same address deleted', n;
  END IF;
END $$;
-- +goose StatementEnd

ALTER TABLE organization_invitation ADD COLUMN token_hash varchar(64) UNIQUE;
UPDATE organization_invitation
SET token_hash = encode(sha256(convert_to(token, 'UTF8')), 'hex'), email = lower(email COLLATE "C");
ALTER TABLE organization_invitation
  ALTER COLUMN token_hash SET NOT NULL,
  DROP COLUMN token,
  ADD CONSTRAINT fk_invitation_inviter FOREIGN KEY (invited_by_id) REFERENCES "user"(id) ON DELETE CASCADE;

ALTER TABLE organization_member
  ADD CONSTRAINT fk_organization_member_user FOREIGN KEY (user_id) REFERENCES "user"(id) ON DELETE CASCADE;

-- Step 6. Tables that keep their ids: only the name of the column and the reference change.
ALTER TABLE template_folder DROP CONSTRAINT template_folder_account_id_fkey;
ALTER TABLE template_folder RENAME COLUMN account_id TO organization_id;
ALTER TABLE template_folder
  ADD CONSTRAINT template_folder_organization_id_fkey FOREIGN KEY (organization_id) REFERENCES organization(id),
  ADD CONSTRAINT template_folder_id_organization_id_key UNIQUE (id, organization_id);
ALTER INDEX template_folder_on_account_id RENAME TO template_folder_on_organization_id;

ALTER TABLE webhook DROP CONSTRAINT webhook_account_id_fkey;
ALTER TABLE webhook RENAME COLUMN account_id TO organization_id;
ALTER TABLE webhook ADD CONSTRAINT webhook_organization_id_fkey FOREIGN KEY (organization_id) REFERENCES organization(id) ON DELETE CASCADE;
ALTER INDEX webhook_on_account_id RENAME TO webhook_on_organization_id;

ALTER TABLE api_key DROP CONSTRAINT api_key_account_id_fkey;
ALTER TABLE api_key RENAME COLUMN account_id TO organization_id;
ALTER TABLE api_key ADD CONSTRAINT api_key_organization_id_fkey FOREIGN KEY (organization_id) REFERENCES organization(id) ON DELETE CASCADE;
ALTER INDEX api_key_on_account_id RENAME TO api_key_on_organization_id;

ALTER TABLE branding_asset DROP CONSTRAINT branding_asset_account_id_fkey;
ALTER TABLE branding_asset RENAME COLUMN account_id TO organization_id;
ALTER TABLE branding_asset ADD CONSTRAINT branding_asset_organization_id_fkey FOREIGN KEY (organization_id) REFERENCES organization(id) ON DELETE CASCADE;
ALTER INDEX idx_branding_asset_account RENAME TO idx_branding_asset_organization;

ALTER TABLE custom_domain DROP CONSTRAINT custom_domain_account_id_fkey;
ALTER TABLE custom_domain RENAME COLUMN account_id TO organization_id;
ALTER TABLE custom_domain ADD CONSTRAINT custom_domain_organization_id_fkey FOREIGN KEY (organization_id) REFERENCES organization(id) ON DELETE CASCADE;
ALTER INDEX idx_custom_domain_account RENAME TO idx_custom_domain_organization;

-- Step 7. Templates without an organization, or with one that does not exist, go to:
-- 1) the organization of the folder; 2) the account of whoever sent it for signing first;
-- 3) the only organization with people, not counting the ones that step 2 has just made;
-- 4) the organization for templates without an owner.
UPDATE template t SET organization_id = COALESCE(
  (SELECT f.organization_id FROM template_folder f WHERE f.id = t.folder_id),
  (SELECT u.account_id FROM submission s JOIN "user" u ON u.id = s.created_by_user_id
   WHERE s.template_id = t.id ORDER BY s.created_at, s.id LIMIT 1),
  (SELECT min(m.organization_id::text)::uuid
   FROM organization_member m JOIN organization o ON o.id = m.organization_id
   WHERE o.personal_user_id IS NULL OR o.id IN (SELECT id FROM legacy_account)
   HAVING count(DISTINCT m.organization_id) = 1),
  '00000000-0000-4000-8000-000000000001')
WHERE NOT EXISTS (SELECT 1 FROM organization o WHERE o.id = t.organization_id);

-- The organization for templates without an owner belongs to the server administrators, or to
-- the earliest user if there are none. Everybody could see these templates before.
-- It may exist already: Down keeps it when it holds more than templates. The empty description is
-- for the version before this migration, which cannot read a NULL there.
INSERT INTO organization (id, name, description)
SELECT '00000000-0000-4000-8000-000000000001', 'Шаблоны без владельца', ''
WHERE EXISTS (SELECT 1 FROM template WHERE organization_id = '00000000-0000-4000-8000-000000000001')
ON CONFLICT (id) DO NOTHING;

INSERT INTO organization_member (organization_id, user_id, role)
SELECT org.id, u.id, 'owner'
FROM organization org
CROSS JOIN "user" u
WHERE org.id = '00000000-0000-4000-8000-000000000001' AND u.archived_at IS NULL
  AND (u.role = 3 OR u.id = (
    SELECT id FROM "user" WHERE archived_at IS NULL ORDER BY role = 3 DESC, created_at, id LIMIT 1))
ON CONFLICT (organization_id, user_id) DO UPDATE SET role = 'owner';

-- A template of an organization in the folder of another tenant moves to a folder with the
-- same name in its own organization.
CREATE TABLE legacy_template_folder (
  id uuid PRIMARY KEY,
  source_id uuid NOT NULL
);

CREATE TEMPORARY TABLE folder_copy ON COMMIT DROP AS
SELECT gen_random_uuid() AS id, f.id AS source_id, t.organization_id
FROM template t
JOIN template_folder f ON f.id = t.folder_id
WHERE f.organization_id <> t.organization_id
GROUP BY f.id, t.organization_id;

INSERT INTO legacy_template_folder SELECT id, source_id FROM folder_copy;
INSERT INTO template_folder (id, name, organization_id, archived_at, created_at, updated_at)
SELECT c.id, f.name, c.organization_id, f.archived_at, f.created_at, f.updated_at
FROM folder_copy c
JOIN template_folder f ON f.id = c.source_id;
UPDATE template t SET folder_id = c.id
FROM folder_copy c
WHERE c.source_id = t.folder_id AND c.organization_id = t.organization_id;

ALTER TABLE template
  ALTER COLUMN organization_id SET NOT NULL,
  ADD CONSTRAINT template_organization_id_fkey FOREIGN KEY (organization_id) REFERENCES organization(id),
  DROP CONSTRAINT template_folder_id_fkey,
  ADD CONSTRAINT template_folder_id_fkey FOREIGN KEY (folder_id, organization_id)
    REFERENCES template_folder(id, organization_id) ON DELETE SET NULL (folder_id);

-- Step 8. A document belongs to the organization of its template if the author is a member or
-- unknown, else to the account of the author.
ALTER TABLE submission ADD COLUMN organization_id uuid REFERENCES organization(id);
UPDATE submission s SET organization_id = COALESCE(
  (SELECT t.organization_id FROM template t
   WHERE t.id = s.template_id AND (s.created_by_user_id IS NULL OR EXISTS (
     SELECT 1 FROM organization_member m WHERE m.organization_id = t.organization_id AND m.user_id = s.created_by_user_id))),
  (SELECT u.account_id FROM "user" u WHERE u.id = s.created_by_user_id));
ALTER TABLE submission ALTER COLUMN organization_id SET NOT NULL;
CREATE INDEX submission_on_organization_id ON submission (organization_id);

-- Step 9. Email templates. System ones keep NULL. The column takes its indexes with it.
UPDATE email_template SET organization_id = account_id WHERE organization_id IS NULL AND account_id IS NOT NULL;
ALTER TABLE email_template DROP COLUMN account_id;
CREATE UNIQUE INDEX unique_global_template_name_locale ON email_template (name, locale) WHERE organization_id IS NULL;

-- Step 10. Settings: the brand gets a table, the geolocation goes to the settings of the server.
CREATE TABLE brand (
  id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  organization_id uuid NOT NULL UNIQUE REFERENCES organization(id) ON DELETE CASCADE,
  settings jsonb NOT NULL DEFAULT '{}'::jsonb,
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now()
);
CREATE TRIGGER tg_updated_at BEFORE UPDATE ON brand FOR EACH ROW EXECUTE FUNCTION fn_updated_at();

INSERT INTO brand (organization_id, settings)
SELECT id, settings->'branding' FROM organization WHERE jsonb_typeof(settings->'branding') = 'object';
UPDATE organization SET settings = settings - 'branding' WHERE jsonb_typeof(settings->'branding') = 'object';

-- The worker used the first account with a MaxMind key, else the first one with a URL, else the
-- server settings. A key in the server settings stays.
INSERT INTO setting (key, value, category)
SELECT 'geolocation', settings->'geolocation', 'geolocation'
FROM organization
WHERE jsonb_typeof(settings->'geolocation') = 'object'
  AND concat(settings->'geolocation'->>'maxmind_license_key', settings->'geolocation'->>'download_url') <> ''
ORDER BY COALESCE(settings->'geolocation'->>'maxmind_license_key', '') = '', created_at, id
LIMIT 1
ON CONFLICT (key) DO UPDATE SET value = setting.value || EXCLUDED.value
WHERE COALESCE(setting.value->>'maxmind_license_key', '') = '';

UPDATE setting s
SET value = s.value || jsonb_strip_nulls(jsonb_build_object(
  'last_updated_at', g.last_updated_at, 'last_updated_source', g.last_updated_source))
FROM (
  SELECT settings->'geolocation'->>'last_updated_at' AS last_updated_at,
    settings->'geolocation'->>'last_updated_source' AS last_updated_source
  FROM organization
  WHERE settings->'geolocation'->>'last_updated_at' <> ''
  ORDER BY 1 DESC
  LIMIT 1
) g
WHERE s.key = 'geolocation' AND COALESCE(s.value->>'last_updated_at', '') < g.last_updated_at;

-- +goose StatementBegin
DO $$
DECLARE
  n int;
BEGIN
  SELECT count(*) INTO n
  FROM organization o
  WHERE o.settings->'geolocation'->>'maxmind_license_key' <> ''
    AND NOT EXISTS (SELECT 1 FROM setting s WHERE s.key = 'geolocation'
      AND s.value->>'maxmind_license_key' = o.settings->'geolocation'->>'maxmind_license_key');
  IF n > 0 THEN
    RAISE WARNING 'tenant migration: MaxMind keys of % account(s) dropped, the server keeps one key', n;
  END IF;
END $$;
-- +goose StatementEnd

UPDATE organization SET settings = settings - 'geolocation'
WHERE jsonb_typeof(settings) = 'object' AND settings ? 'geolocation';

-- Step 11. Favorites had no foreign keys.
-- +goose StatementBegin
DO $$
DECLARE
  n int;
BEGIN
  DELETE FROM template_favorite f
  WHERE NOT EXISTS (SELECT 1 FROM template t WHERE t.id = f.template_id)
     OR NOT EXISTS (SELECT 1 FROM "user" u WHERE u.id = f.user_id);
  GET DIAGNOSTICS n = ROW_COUNT;
  IF n > 0 THEN
    RAISE WARNING 'tenant migration: % favorite(s) without a template or a user deleted', n;
  END IF;
END $$;
-- +goose StatementEnd

ALTER TABLE template_favorite
  ADD CONSTRAINT template_favorite_template_id_fkey FOREIGN KEY (template_id) REFERENCES template(id) ON DELETE CASCADE,
  ADD CONSTRAINT template_favorite_user_id_fkey FOREIGN KEY (user_id) REFERENCES "user"(id) ON DELETE CASCADE;

-- Step 12. Nothing refers to accounts any more.
ALTER TABLE organization DROP COLUMN owner_id;
ALTER TABLE "user" DROP COLUMN account_id;
DROP TABLE account;

ALTER TABLE "user" ENABLE TRIGGER tg_updated_at;
ALTER TABLE template ENABLE TRIGGER tg_updated_at;
ALTER TABLE submission ENABLE TRIGGER tg_updated_at;
ALTER TABLE organization ENABLE TRIGGER update_organization_updated_at;
ALTER TABLE organization_member ENABLE TRIGGER update_organization_member_updated_at;

-- +goose Down

-- Restores the schema and gives every row a place in it. The old schema has no place for:
-- session_version, last_organization_id, people and invitations of a personal organization, the
-- original invitation tokens, and archived_at, brand, timezone, locale and settings of an
-- organization that was not an account.
-- Webhooks and keys of such an organization go to the account of its owner and are switched off.
-- A template made after Up in the organization for templates without an owner becomes one of them:
-- everybody on the server sees it.
-- To get exactly the old data back, restore the pg_dump instead.

LOCK TABLE "user", organization, organization_member, organization_invitation, template_folder,
  template, template_favorite, submission, webhook, api_key, branding_asset, custom_domain,
  email_template, brand IN ACCESS EXCLUSIVE MODE;

ALTER TABLE "user" DISABLE TRIGGER tg_updated_at;
ALTER TABLE template DISABLE TRIGGER tg_updated_at;
ALTER TABLE template_folder DISABLE TRIGGER tg_updated_at;
ALTER TABLE organization DISABLE TRIGGER update_organization_updated_at;
ALTER TABLE organization_member DISABLE TRIGGER update_organization_member_updated_at;

-- Accounts: the personal organizations and everything that was an account.
CREATE TABLE account (
  id uuid DEFAULT gen_random_uuid() PRIMARY KEY,
  name varchar NOT NULL,
  timezone varchar NOT NULL,
  locale varchar NOT NULL,
  created_at timestamp DEFAULT now(),
  updated_at timestamp DEFAULT now(),
  settings jsonb NOT NULL DEFAULT '{}'::jsonb,
  type varchar(20) NOT NULL DEFAULT 'personal',
  CONSTRAINT check_account_type CHECK (type IN ('personal', 'organization'))
);
CREATE TRIGGER tg_updated_at BEFORE UPDATE ON account FOR EACH ROW EXECUTE FUNCTION fn_updated_at();

INSERT INTO account (id, name, timezone, locale, created_at, updated_at, settings, type)
SELECT o.id, o.name, o.timezone, o.locale, o.created_at, o.updated_at,
  CASE WHEN b.id IS NULL THEN o.settings
    ELSE CASE WHEN jsonb_typeof(o.settings) = 'object' THEN o.settings ELSE '{}' END || jsonb_build_object('branding', b.settings)
  END,
  COALESCE(l.type, 'personal')
FROM organization o
LEFT JOIN legacy_account l ON l.id = o.id
LEFT JOIN brand b ON b.organization_id = o.id
WHERE o.personal_user_id IS NOT NULL OR l.id IS NOT NULL;

-- A user returns to the old account while still a member of it, else has the personal one.
ALTER TABLE "user" ADD COLUMN account_id uuid;
UPDATE "user" u SET account_id = COALESCE(
  (SELECT l.account_id FROM legacy_user_account l
   JOIN organization_member m ON m.organization_id = l.account_id AND m.user_id = l.user_id
   WHERE l.user_id = u.id),
  (SELECT o.id FROM organization o WHERE o.personal_user_id = u.id));
ALTER TABLE "user"
  ALTER COLUMN account_id SET NOT NULL,
  ADD CONSTRAINT user_account_id_fkey FOREIGN KEY (account_id) REFERENCES account(id) ON DELETE CASCADE,
  DROP COLUMN last_organization_id,
  DROP COLUMN session_version;
CREATE INDEX users_on_account_id ON "user" (account_id);

-- +goose StatementBegin
DO $$
DECLARE
  members int;
  invitations int;
  brands int;
  preferences int;
  webhooks int;
  keys int;
BEGIN
  SELECT count(*) INTO members
  FROM organization_member m
  JOIN account a ON a.id = m.organization_id
  JOIN organization o ON o.id = m.organization_id
  JOIN "user" u ON u.id = m.user_id
  WHERE u.account_id <> a.id AND o.personal_user_id IS DISTINCT FROM u.id;
  SELECT count(*) INTO invitations FROM organization_invitation WHERE organization_id IN (SELECT id FROM account);
  SELECT count(*) INTO brands FROM brand WHERE organization_id NOT IN (SELECT id FROM account);
  SELECT count(*) INTO preferences FROM organization
  WHERE id NOT IN (SELECT id FROM account) AND (timezone <> 'UTC' OR locale <> 'en' OR settings <> '{}');
  SELECT count(*) INTO webhooks FROM webhook WHERE enabled AND organization_id NOT IN (SELECT id FROM account);
  SELECT count(*) INTO keys FROM api_key WHERE enabled AND organization_id NOT IN (SELECT id FROM account);
  IF members + invitations + brands + preferences + webhooks + keys > 0 THEN
    RAISE WARNING 'tenant rollback: no place in the old schema for % member(s) and % invitation(s) of personal organizations, % brand(s) of organizations and the timezone, locale or settings of % organization(s); % webhook(s) and % key(s) of organizations switched off',
      members, invitations, brands, preferences, webhooks, keys;
  END IF;
END $$;
-- +goose StatementEnd

DROP TABLE brand;

ALTER TABLE template
  DROP CONSTRAINT template_folder_id_fkey,
  DROP CONSTRAINT template_organization_id_fkey,
  ALTER COLUMN organization_id DROP NOT NULL;
ALTER TABLE template_favorite
  DROP CONSTRAINT template_favorite_template_id_fkey,
  DROP CONSTRAINT template_favorite_user_id_fkey;
ALTER TABLE submission DROP COLUMN organization_id;

-- Templates without an owner become ownerless again. Their organization goes if it holds nothing else.
UPDATE template SET organization_id = NULL, folder_id = NULL WHERE organization_id = '00000000-0000-4000-8000-000000000001';
DELETE FROM organization o
WHERE o.id = '00000000-0000-4000-8000-000000000001'
  AND NOT EXISTS (SELECT 1 FROM template_folder x WHERE x.organization_id = o.id)
  AND NOT EXISTS (SELECT 1 FROM webhook x WHERE x.organization_id = o.id)
  AND NOT EXISTS (SELECT 1 FROM api_key x WHERE x.organization_id = o.id)
  AND NOT EXISTS (SELECT 1 FROM branding_asset x WHERE x.organization_id = o.id)
  AND NOT EXISTS (SELECT 1 FROM custom_domain x WHERE x.organization_id = o.id)
  AND NOT EXISTS (SELECT 1 FROM email_template x WHERE x.organization_id = o.id)
  AND NOT EXISTS (SELECT 1 FROM organization_invitation x WHERE x.organization_id = o.id);

-- Members and inviters are accounts again. People of one account become one member with their highest role.
ALTER TABLE organization_member DROP CONSTRAINT fk_organization_member_user;
DELETE FROM organization_member m
USING (
  SELECT m.id, row_number() OVER (
    PARTITION BY m.organization_id, u.account_id
    ORDER BY array_position(ARRAY['owner', 'admin', 'member', 'viewer'], m.role::text), m.joined_at, m.id) AS place
  FROM organization_member m
  JOIN "user" u ON u.id = m.user_id
) ranked
WHERE ranked.id = m.id AND ranked.place > 1;
UPDATE organization_member m SET user_id = u.account_id FROM "user" u WHERE u.id = m.user_id;
ALTER TABLE organization_member
  ADD CONSTRAINT fk_organization_member_user FOREIGN KEY (user_id) REFERENCES account(id) ON DELETE CASCADE;

-- The hash stands in for the token: links that were sent stop working, the rows stay.
ALTER TABLE organization_invitation DROP CONSTRAINT fk_invitation_inviter;
UPDATE organization_invitation i SET invited_by_id = u.account_id FROM "user" u WHERE u.id = i.invited_by_id;
ALTER TABLE organization_invitation ADD COLUMN token varchar(255) UNIQUE;
UPDATE organization_invitation SET token = token_hash;
ALTER TABLE organization_invitation
  ALTER COLUMN token SET NOT NULL,
  DROP COLUMN token_hash,
  ADD CONSTRAINT fk_invitation_inviter FOREIGN KEY (invited_by_id) REFERENCES account(id) ON DELETE CASCADE;
CREATE INDEX idx_organization_invitation_token ON organization_invitation (token);

-- Owners of the organizations that stay. One without members gets a new account without users.
ALTER TABLE organization ADD COLUMN owner_id uuid;
UPDATE organization o SET owner_id = COALESCE(
  (SELECT m.user_id FROM organization_member m WHERE m.organization_id = o.id
   ORDER BY array_position(ARRAY['owner', 'admin', 'member', 'viewer'], m.role::text), m.joined_at, m.id LIMIT 1),
  gen_random_uuid())
WHERE o.id NOT IN (SELECT id FROM account);
INSERT INTO account (id, name, timezone, locale)
SELECT o.owner_id, o.name, o.timezone, o.locale
FROM organization o
WHERE o.owner_id IS NOT NULL AND NOT EXISTS (SELECT 1 FROM account a WHERE a.id = o.owner_id);

-- Folders that the migration made: the templates return to the original if its account is in the organization.
UPDATE template t SET folder_id = f.id
FROM legacy_template_folder l
JOIN template_folder f ON f.id = l.source_id
WHERE l.id = t.folder_id
  AND EXISTS (SELECT 1 FROM organization_member m WHERE m.organization_id = t.organization_id AND m.user_id = f.organization_id);
DELETE FROM template_folder f
USING legacy_template_folder l
WHERE l.id = f.id AND NOT EXISTS (SELECT 1 FROM template t WHERE t.folder_id = f.id);

-- What belongs to an organization goes to the account of its owner. Its webhooks and keys are
-- switched off: they would watch and open the account of the owner.
ALTER TABLE template_folder DROP CONSTRAINT template_folder_organization_id_fkey;
UPDATE template_folder x SET organization_id = o.owner_id FROM organization o WHERE o.id = x.organization_id AND o.owner_id IS NOT NULL;
ALTER TABLE webhook DROP CONSTRAINT webhook_organization_id_fkey;
UPDATE webhook x SET organization_id = o.owner_id, enabled = false FROM organization o WHERE o.id = x.organization_id AND o.owner_id IS NOT NULL;
ALTER TABLE api_key DROP CONSTRAINT api_key_organization_id_fkey;
UPDATE api_key x SET organization_id = o.owner_id, enabled = false FROM organization o WHERE o.id = x.organization_id AND o.owner_id IS NOT NULL;
ALTER TABLE branding_asset DROP CONSTRAINT branding_asset_organization_id_fkey;
UPDATE branding_asset x SET organization_id = o.owner_id FROM organization o WHERE o.id = x.organization_id AND o.owner_id IS NOT NULL;
ALTER TABLE custom_domain DROP CONSTRAINT custom_domain_organization_id_fkey;
UPDATE custom_domain x SET organization_id = o.owner_id FROM organization o WHERE o.id = x.organization_id AND o.owner_id IS NOT NULL;

-- A template without a folder and an organization is visible to everyone in the old version, so
-- templates of accounts get the folder "Restored".
INSERT INTO template_folder (name, organization_id)
SELECT DISTINCT 'Restored', t.organization_id
FROM template t
JOIN account a ON a.id = t.organization_id
WHERE t.folder_id IS NULL
  AND NOT EXISTS (SELECT 1 FROM template_folder f
    WHERE f.organization_id = t.organization_id AND f.name = 'Restored' AND f.archived_at IS NULL);
UPDATE template t SET folder_id = f.id
FROM template_folder f
WHERE t.folder_id IS NULL AND t.organization_id IN (SELECT id FROM account)
  AND f.organization_id = t.organization_id AND f.name = 'Restored' AND f.archived_at IS NULL;
UPDATE template SET organization_id = NULL WHERE organization_id IN (SELECT id FROM account);

-- Email templates of accounts. The index goes first: two accounts may have the same name.
DROP INDEX unique_global_template_name_locale;
ALTER TABLE email_template ADD COLUMN account_id uuid REFERENCES account(id) ON DELETE CASCADE;
UPDATE email_template SET account_id = organization_id, organization_id = NULL WHERE organization_id IN (SELECT id FROM account);
-- The old index held the templates of all organizations together and allowed a name only once.
-- By now two organizations may have the same name, so the index covers the system templates only.
CREATE UNIQUE INDEX unique_global_template_name_locale ON email_template (name, locale) WHERE account_id IS NULL AND organization_id IS NULL;
CREATE UNIQUE INDEX unique_account_template_name_locale ON email_template (account_id, name, locale) WHERE account_id IS NOT NULL;
CREATE INDEX idx_email_template_account ON email_template (account_id);

-- Only real organizations stay.
DELETE FROM organization WHERE id IN (SELECT id FROM account);
ALTER TABLE organization
  ALTER COLUMN owner_id SET NOT NULL,
  ADD CONSTRAINT fk_organization_owner FOREIGN KEY (owner_id) REFERENCES account(id) ON DELETE CASCADE,
  DROP COLUMN personal_user_id,
  DROP COLUMN timezone,
  DROP COLUMN locale,
  DROP COLUMN settings,
  DROP COLUMN archived_at;
CREATE INDEX idx_organization_owner_id ON organization (owner_id);

-- Old names and references.
ALTER TABLE template_folder DROP CONSTRAINT template_folder_id_organization_id_key;
ALTER TABLE template_folder RENAME COLUMN organization_id TO account_id;
ALTER TABLE template_folder ADD CONSTRAINT template_folder_account_id_fkey FOREIGN KEY (account_id) REFERENCES account(id);
ALTER INDEX template_folder_on_organization_id RENAME TO template_folder_on_account_id;
ALTER TABLE template ADD CONSTRAINT template_folder_id_fkey FOREIGN KEY (folder_id) REFERENCES template_folder(id);

ALTER TABLE webhook RENAME COLUMN organization_id TO account_id;
ALTER TABLE webhook ADD CONSTRAINT webhook_account_id_fkey FOREIGN KEY (account_id) REFERENCES account(id) ON DELETE CASCADE;
ALTER INDEX webhook_on_organization_id RENAME TO webhook_on_account_id;

ALTER TABLE api_key RENAME COLUMN organization_id TO account_id;
ALTER TABLE api_key ADD CONSTRAINT api_key_account_id_fkey FOREIGN KEY (account_id) REFERENCES account(id) ON DELETE CASCADE;
ALTER INDEX api_key_on_organization_id RENAME TO api_key_on_account_id;

ALTER TABLE branding_asset RENAME COLUMN organization_id TO account_id;
ALTER TABLE branding_asset ADD CONSTRAINT branding_asset_account_id_fkey FOREIGN KEY (account_id) REFERENCES account(id) ON DELETE CASCADE;
ALTER INDEX idx_branding_asset_organization RENAME TO idx_branding_asset_account;

ALTER TABLE custom_domain RENAME COLUMN organization_id TO account_id;
ALTER TABLE custom_domain ADD CONSTRAINT custom_domain_account_id_fkey FOREIGN KEY (account_id) REFERENCES account(id) ON DELETE CASCADE;
ALTER INDEX idx_custom_domain_organization RENAME TO idx_custom_domain_account;

DROP TABLE legacy_template_folder;
DROP TABLE legacy_user_account;
DROP TABLE legacy_account;

ALTER TABLE "user" ENABLE TRIGGER tg_updated_at;
ALTER TABLE template ENABLE TRIGGER tg_updated_at;
ALTER TABLE template_folder ENABLE TRIGGER tg_updated_at;
ALTER TABLE organization ENABLE TRIGGER update_organization_updated_at;
ALTER TABLE organization_member ENABLE TRIGGER update_organization_member_updated_at;
