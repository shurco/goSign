-- The texts of the system emails are files of the build now, see internal/mail/templates. The table
-- keeps only what an organization has written itself.

-- +goose Up

-- +goose StatementBegin
DO $$
DECLARE
  strange bigint;
BEGIN
  SELECT count(*) INTO strange FROM email_template
  WHERE organization_id IS NULL
    AND (is_system AND name IN ('base', 'invitation', 'reminder', 'completed') AND locale IN ('de', 'en', 'es', 'fr', 'it', 'pt', 'ru')) IS NOT TRUE;
  IF strange > 0 THEN
    RAISE EXCEPTION '% email template(s) without an organization are not from Firmisto. This migration changed nothing. Find them with SELECT * FROM email_template WHERE organization_id IS NULL AND (is_system AND name IN (''base'', ''invitation'', ''reminder'', ''completed'') AND locale IN (''de'', ''en'', ''es'', ''fr'', ''it'', ''pt'', ''ru'')) IS NOT TRUE, give each one an organization or delete it, and run the migration again.', strange;
  END IF;
END $$;
-- +goose StatementEnd

DELETE FROM email_template WHERE organization_id IS NULL;

DROP INDEX unique_global_template_name_locale;
ALTER TABLE email_template
  DROP COLUMN is_system,
  ALTER COLUMN organization_id SET NOT NULL;

-- +goose Down

-- The system rows do not come back: the version before shows an empty list of them, and it never
-- used them to send an email.
ALTER TABLE email_template
  ADD COLUMN is_system boolean DEFAULT FALSE,
  ALTER COLUMN organization_id DROP NOT NULL;
CREATE UNIQUE INDEX unique_global_template_name_locale ON email_template (name, locale) WHERE organization_id IS NULL;
