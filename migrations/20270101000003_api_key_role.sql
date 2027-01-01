-- A role of an API key, and the last characters of the key, which tell one key from another in the
-- list. The keys that exist keep the rights that every key had: admin. Their last characters are
-- unknown, only the hash of a key is stored.

-- +goose Up

ALTER TABLE api_key
  ADD COLUMN role text NOT NULL DEFAULT 'admin' CHECK (role IN ('viewer', 'member', 'admin')),
  ADD COLUMN hint text NOT NULL DEFAULT '';
-- A new key that does not name a role gets the smallest one.
ALTER TABLE api_key ALTER COLUMN role SET DEFAULT 'viewer';

-- +goose Down

-- Without a role every key has full rights, so the smaller ones are switched off.
UPDATE api_key SET enabled = false WHERE role <> 'admin';
ALTER TABLE api_key DROP COLUMN role, DROP COLUMN hint;
