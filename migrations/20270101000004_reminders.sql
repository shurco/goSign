-- Automatic reminders. The deadline has its column already. The defaults of an organization are in
-- organization.settings, key documents.

-- +goose Up

-- Days after an invitation. Empty means no automatic reminders, also none before the deadline.
ALTER TABLE document ADD COLUMN reminder_days int[] NOT NULL DEFAULT '{}';

-- +goose Down

-- A version without reminders has nobody to run these jobs.
DELETE FROM job WHERE kind = 'signer.remind';
ALTER TABLE document DROP COLUMN reminder_days;
