-- Emails and SMS go through the table job. No version of Firmisto has written to notification.

-- +goose Up

-- +goose StatementBegin
DO $$
DECLARE
  found bigint;
BEGIN
  LOCK TABLE notification;
  SELECT count(*) INTO found FROM notification;
  IF found > 0 THEN
    RAISE EXCEPTION 'The table notification has % row(s) that are not from Firmisto. This migration changed nothing. Save them if you need them, empty the table with DELETE FROM notification, and run the migration again.', found;
  END IF;
END $$;
-- +goose StatementEnd

DROP TABLE notification;

-- +goose Down

CREATE TABLE notification (
  id uuid DEFAULT gen_random_uuid(),
  type varchar(20) NOT NULL,
  recipient varchar(255) NOT NULL,
  template_name varchar(100),
  subject varchar(500),
  body text,
  context_json jsonb NOT NULL DEFAULT '{}'::jsonb,
  status varchar(20) NOT NULL DEFAULT 'pending',
  scheduled_at timestamp NOT NULL DEFAULT NOW(),
  sent_at timestamp DEFAULT NULL,
  related_type varchar(50),
  related_id uuid,
  error_message text,
  retry_count int DEFAULT 0,
  created_at timestamp DEFAULT NOW(),
  updated_at timestamp DEFAULT NOW(),
  PRIMARY KEY (id)
);
CREATE INDEX notification_on_status_scheduled ON notification (status, scheduled_at);
CREATE INDEX notification_on_related ON notification (related_type, related_id);
