-- The verification looks for the finished file that somebody sends by its hash.

-- +goose Up

CREATE INDEX file_signed_on_sha256 ON file (sha256) WHERE kind = 'signed';

-- +goose Down

DROP INDEX file_signed_on_sha256;
