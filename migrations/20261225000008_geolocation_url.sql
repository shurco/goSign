-- Firmisto no longer downloads the GeoLite2 database from a short link of an unknown owner.
-- An address that an administrator entered stays.

-- +goose Up

UPDATE setting SET value = value - 'download_url'
WHERE key = 'geolocation' AND value->>'download_url' = 'https://git.io/GeoLite2-City.mmdb';

-- +goose Down

UPDATE setting SET value = value || '{"download_url": "https://git.io/GeoLite2-City.mmdb"}'
WHERE key = 'geolocation' AND NOT value ? 'download_url';
