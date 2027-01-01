-- +goose Up
-- 20260124000001 wrote a mail server of a developer into every database. It never could send, and the
-- screens took it for one that was set up. Settings that somebody has saved have "smtp_auth".
-- The port goes with it: an empty one would be refused by a save that names no port.
UPDATE setting
SET value = (value - 'smtp_port') || '{"smtp_host": "", "from_email": ""}'
WHERE key = 'smtp'
  AND value->>'smtp_host' = 'localhost'
  AND value->>'smtp_port' = '1025'
  AND value->>'from_email' = 'noreply@firmisto.local'
  AND value->>'smtp_user' = ''
  AND NOT value ? 'smtp_auth';

-- +goose Down
-- The values were of no use, there is nothing to bring back.
