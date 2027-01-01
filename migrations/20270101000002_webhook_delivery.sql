-- The log of webhook deliveries, and why the server has switched a webhook off. internal/webhooks
-- writes both.

-- +goose Up

ALTER TABLE webhook ADD COLUMN disabled_reason text NOT NULL DEFAULT ''
  CHECK (disabled_reason IN ('', 'gone', 'failing'));

-- One event to one webhook. It is also the state of the retries: the queue only wakes the next try.
CREATE TABLE webhook_delivery (
  id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  organization_id uuid NOT NULL REFERENCES organization(id) ON DELETE CASCADE,
  webhook_id uuid NOT NULL REFERENCES webhook(id) ON DELETE CASCADE,
  event_id text NOT NULL, -- the header webhook-id, the same in every webhook and in every try
  event_type text NOT NULL,
  payload text NOT NULL, -- not json: every try sends the same bytes
  state text NOT NULL DEFAULT 'pending' CHECK (state IN ('pending', 'delivered', 'failed')),
  tries int NOT NULL DEFAULT 0, -- in this round: a replay starts another one
  attempts jsonb NOT NULL DEFAULT '[]', -- the last ten
  next_attempt_at timestamptz,
  created_at timestamptz NOT NULL DEFAULT now(),
  delivered_at timestamptz,
  UNIQUE (webhook_id, event_id) -- an event that is published again adds nothing
);
CREATE INDEX webhook_delivery_on_webhook ON webhook_delivery (webhook_id, created_at DESC, id);
CREATE INDEX webhook_delivery_on_created_at ON webhook_delivery (created_at);

-- +goose Down

-- Only the log goes, no document is touched.
DROP TABLE webhook_delivery;
ALTER TABLE webhook DROP COLUMN disabled_reason;
