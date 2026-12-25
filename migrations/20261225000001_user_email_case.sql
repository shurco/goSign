-- Two users cannot have addresses that differ only in the case of ASCII letters.
-- The expression is the one of lowerEmail in internal/queries: sign-in finds the user with it.

-- +goose Up

-- +goose StatementBegin
DO $$
DECLARE
  emails text;
BEGIN
  SELECT string_agg(email, ', ' ORDER BY email COLLATE "C") INTO emails FROM "user" u
  WHERE EXISTS (SELECT 1 FROM "user" o WHERE o.id <> u.id AND lower(o.email COLLATE "C") = lower(u.email COLLATE "C"));
  IF emails IS NOT NULL THEN
    RAISE EXCEPTION 'Users have addresses that differ only in upper and lower case: %. Nothing was changed. Change or delete all but one of each and run the migration again.', emails;
  END IF;
END $$;
-- +goose StatementEnd

CREATE UNIQUE INDEX user_on_lower_email ON "user" (lower(email COLLATE "C"));
DROP INDEX users_on_email;

-- +goose Down

CREATE UNIQUE INDEX users_on_email ON "user" (email);
DROP INDEX user_on_lower_email;
