# Upgrading goSign

Between releases, starting with `v1.0.0-rc.1`, an upgrade keeps your data. Before you start, read the [change log](../CHANGELOG.md) for the versions between yours and the new one.

No release has been published yet. Of the builds before `v1.0.0-rc.1`, the code of 1 January 2027 (commit `36b4c02`) and later upgrades with its data: [from a build with nginx](#from-a-build-with-nginx) or, for a build that already has one image, as a release does. Data of older builds may not be carried over. `migrate` then stops and says so, see [Older builds](#older-builds).

## Upgrade a release

Run the commands in the folder of goSign, in this order. Stop the server and the worker before the backup, so that nothing is signed between the backup and the upgrade.

```sh
docker compose stop server worker
scripts/backup                  # see BACKUP.md; note the name of the archive
git fetch --tags
git checkout v1.0.0-rc.2        # the version you want; without a release: git pull
```

In `.env` set `GOSIGN_VERSION` to the new version. It is the tag of the image, so a new name keeps the old image for the way back. Then get the image, apply the migrations and start:

```sh
GIT_COMMIT=$(git rev-parse --short HEAD) docker compose build  # there are no published images yet
docker compose run --rm migrate
docker compose up -d --wait --remove-orphans
docker compose exec server gosign version
```

If a step fails or is interrupted, solve the cause and run that step again. Each migration is one transaction: it is applied as a whole or not at all. The server and the worker do not start until the database has exactly the migrations of their version, and their log names the command.

Registration is closed by default now: a new person needs an [invitation](API_AUTHENTICATION.md#invitations), and the sign-in page no longer offers to create an account. If your server relies on open registration, a server administrator turns it on again after the upgrade, under Settings, Registration, or with [`PUT /v1/server/settings/registration`](API_AUTHENTICATION.md#who-can-register) and `{"mode":"open"}`.

### Back to the release before

An old version does not start with the database of a newer one. Go back with the backup that you made before the upgrade. Everything that happened after it is lost.

```sh
docker compose stop server worker
git checkout v1.0.0-rc.1        # the version of the backup
# in .env set GOSIGN_VERSION back
scripts/restore --force ../gosign-backups/gosign-<time>.tar
```

The database of the newer version stays under another name until you drop it, see [Restore](BACKUP.md#restore).

## From a build with nginx

These builds had an `nginx` service, three images and a server called `gosign`. `scripts/backup` does not work with them, so step 1 makes the backup by hand. CI runs the `bash` blocks of steps 1, 3, 4 and 5 on an installation of commit `36b4c02`.

The commands assume the project name `gosign` and the database and user `goSign`, as in the old `.env.example`. `docker volume ls` shows `gosign_postgres_data` then. With another prefix, set `COMPOSE_PROJECT_NAME` to it in `.env` and use it in step 3, or goSign starts with an empty database. If the database still runs on PostgreSQL 17, move it after step 2 with [PostgreSQL 17 to 18](#postgresql-17-to-18), then run `docker compose stop server worker` and go on with step 3.

### 1. Stop and back up, with the old code

```bash
(
set -e
umask 077 # the backup holds documents, password hashes and the keys in .env
docker compose stop gosign worker
mkdir ../gosign-backup
cp .env ../gosign-backup/env
docker compose exec -T postgres pg_dump -U goSign goSign > ../gosign-backup/gosign.sql
grep -q 'PostgreSQL database dump complete' ../gosign-backup/gosign.sql
docker compose run -T --rm --no-deps --user root --entrypoint sh gosign \
  -c 'cd /app && tar -cz lc_*' > ../gosign-backup/files.tar.gz
tar -tzf ../gosign-backup/files.tar.gz > /dev/null
docker compose down
echo done
)
```

`docker compose down` removes the containers and the old networks, which would be in the way of the new one. The volumes stay. If the block stops before that, `docker compose start gosign worker` brings the old version back. Installations from before commit `8ab70b7` have no `worker` service: leave that word out.

### 2. Get the new code and change `.env`

```sh
git pull
```

In `.env`:

- Add `GOSIGN_VERSION`, the tag that the new image gets, for example `dev`.
- Set `GOSIGN_APP_URL` to the address that people opened until now, for example `http://app.localhost`. It replaces `APP_DOMAIN`, `PUBLIC_SCHEME` and `API_DOMAIN`. Signing links that you have sent start with this address and keep working only while goSign answers there.
- The server listens on `127.0.0.1:8088` now, no longer on port 80. Point [your proxy](../README.md#a-proxy-in-front-of-gosign) at it, or use the [`tls` profile](INSTALL.md#with-the-built-in-proxy) for an `https` address. For plain HTTP on port 80, as nginx served it, add `GOSIGN_LISTEN=0.0.0.0:80`.
- Keep `GOSIGN_JWT_SECRET` and `GOSIGN_SECRET_KEY` as they are. One exception: a `GOSIGN_JWT_SECRET` that still says `change_me_in_production`, as the old example did, is known to everybody. Write a new one (`openssl rand -hex 32`).
- `POSTGRES_PASSWORD` and `REDIS_PASSWORD` are required now. If there was no `POSTGRES_PASSWORD` line, the database has the password `postgresPassword`: write that one. In every case give the password that the database was created with, because a new value in `.env` does not change it. `REDIS_PASSWORD` may be new, and should be if it says `change_me_in_production`.

### 3. Build the image and move the files

The files get a new volume and a new owner.

```bash
GIT_COMMIT=$(git rev-parse --short HEAD) docker compose build
docker compose run -T --rm --no-deps --user root -v gosign_gosign_files:/from:ro \
  --entrypoint sh server -c 'cp -a /from/. /data/lc_files/ && chown -R gosign:gosign /data'
```

Installations with the volumes `gosign_lc_pages`, `gosign_lc_signed` and `gosign_lc_uploads` are older than the file store. Their templates and documents are [not carried over](#documents-of-earlier-versions), so there is nothing to copy.

### 4. Apply the migrations

```bash
docker compose run --rm migrate
```

### 5. Start

```bash
docker compose up -d --wait
```

If people register on their own on your server: registration is closed by default now, and [Upgrade a release](#upgrade-a-release) says how to open it.

Sign in and open a few documents. When you are sure that you will not go back, remove the old volumes by hand. goSign does not use `gosign_gosign_files` and `gosign_gosign_base` any more, nor the volumes of earlier versions:

```sh
docker volume rm gosign_gosign_files gosign_gosign_base
docker volume rm gosign_gosign_lc_pages gosign_gosign_lc_signed gosign_gosign_lc_uploads gosign_gosign_lc_tmp gosign_gosign_assets
```

### Back to the build with nginx

Everything that happened after the upgrade is lost. Run `docker compose down` with the new code, then get the old code again (`git checkout <commit>`). The images of the old version are still on the machine. The first command below overwrites `.env`, so save `GOSIGN_SECRET_KEY` from it if you added the key during the upgrade.

```sh
(
set -e
grep -q 'PostgreSQL database dump complete' ../gosign-backup/gosign.sql
tar -tzf ../gosign-backup/files.tar.gz > /dev/null
cp ../gosign-backup/env .env
docker compose up -d --wait postgres
docker compose exec -T postgres dropdb -U goSign --force goSign
docker compose exec -T postgres createdb -U goSign goSign
docker compose exec -T postgres psql -q -v ON_ERROR_STOP=1 --single-transaction \
  -U goSign -d goSign < ../gosign-backup/gosign.sql > /dev/null
docker compose run -T --rm --no-deps --user root --entrypoint tar gosign \
  -xz -C /app < ../gosign-backup/files.tar.gz
docker compose up -d --remove-orphans
echo done
)
```

## Older builds

The notes below are for code from before 1 January 2027. Read those that apply to you before step 2 above.

`GOSIGN_JWT_SECRET` must be set in `.env`. Compose stops with an error without it.

`GOSIGN_SECRET_KEY` must be set too, see the [configuration](../README.md#configuration). goSign does not use the [secrets](../README.md#secrets-in-the-database) that were stored without encryption. After the upgrade, enter those of the server again and create the [webhooks](../README.md#webhooks) again, or send their secrets with `PUT /v1/settings/webhooks/:id`. Users with two-factor authentication must turn it off before the upgrade and on again after it: the migration stops while somebody has it on. Links for password reset, email verification and invitations to an organization that were sent before stop working. Send the invitations again.

When you enter the SMTP password, check the encryption and the sign-in on the same page. Settings from before this choice existed count as STARTTLS with PLAIN.

The copy of `.env` in the backup of step 1 was made before you added the key, so save the key separately. Later copies of `.env` contain it: do not keep them together with a dump of the database.

The server and the worker do not start without `GOSIGN_APP_URL`. `compose.yaml` takes it from `.env`.

The worker is no longer optional, because it [sends all emails, SMS and webhooks](../README.md#what-needs-the-worker). Webhooks to internal addresses fail until you set [`GOSIGN_ALLOWED_PRIVATE_NETS`](../README.md#configuration), and a webhook that fails for three days is disabled. [docs/WEBHOOKS.md](WEBHOOKS.md#delivery) tells how to enable it again.

If you do not use our `compose.yaml`, change your own setup too:

- Give the server and the worker the same data folder, `GOSIGN_DATA_DIR`, by default the folder of the program. In containers that is one volume for both, writable for the user `gosign`.
- Give each of them 1 GB of memory, see [Limits for PDF files](../README.md#limits-for-pdf-files).
- Start the worker with the same `GOSIGN_JWT_SECRET`, `GOSIGN_SECRET_KEY`, `GOSIGN_POSTGRES_URL`, `GOSIGN_APP_URL` and `GOSIGN_ALLOWED_PRIVATE_NETS` as the server.
- Send everything on your domain to the server, which has the web app and the API, and set up the proxy as [A proxy in front of goSign](../README.md#a-proxy-in-front-of-gosign) says.
- If you build the server without our Dockerfile, build the web app first, see [Development](../README.md#development).

Only administrators can open the server settings now. An installation that already has users does not get an administrator automatically, so use [`make-admin`](../README.md#first-user-and-administrators).

### Documents of earlier versions

Data of versions before 1.0 is not carried over. If your code is from before 30 December 2026 and the database has templates, documents or their history, a migration stops and names the table and the number of rows. `20261230000002_drop_submission` checks the documents and their history (the tables `submission` and `event`). `20261230000005_drop_storage` checks templates, documents and stored files (`template`, `document` and `storage_attachment`), because their pages are in folders that goSign no longer reads. `20261231000001_template_content` checks templates, also those of a development database from 30 or 31 December 2026: they are stored in a new shape, and old ones are not translated. For example:

```text
submission has 12 rows. Data of versions before 1.0 is not carried over. Nothing was deleted.
To keep it, restore the backup and run the old version. To go on, start with an empty database.
```

The migration that stops deletes nothing, and the server does not start. The migrations before it have already run, so the old version may not work with this database either. You have two ways:

- Keep the data: [go back](#back-to-the-build-with-nginx) with the backup of step 1.
- Start with an empty database. The commands delete everything in it, the users and the templates too, and the files. A [setup link](../README.md#first-user-and-administrators) creates the administrator again. The volumes of the old version that `compose.yaml` no longer names stay until you remove them, see [From a build with nginx](#from-a-build-with-nginx).

```bash
docker compose down -v
docker compose up -d
```

If the message names `webhook`, there are no documents in the way, only webhooks that wait for events with the old names `submission.*` and `submitter.*`. Nothing sends these any more. Write down where they lead:

```bash
docker compose exec -T postgres psql -U goSign -d goSign <<'SQL'
SELECT organization_id, url, events FROM webhook WHERE events::text LIKE '%"submission.%' OR events::text LIKE '%"submitter.%';
SQL
```

Then delete them, start again and create them with the [new events](WEBHOOKS.md#events). The other webhooks stay:

```bash
docker compose exec -T postgres psql -U goSign -d goSign <<'SQL'
DELETE FROM webhook WHERE events::text LIKE '%"submission.%' OR events::text LIKE '%"submitter.%';
SQL
docker compose up -d
```

### Accounts became organizations

This applies if your code is from before 25 December 2026. The migration turns every account into an organization and gives every user a personal one. Templates, webhooks and API keys stay. The server and the worker must not run during the migration, so do not skip step 1 above. It takes seconds in a usual installation.

After the start:

- Everybody has to sign in again.
- People who shared one account are in one organization now and see each other's documents. Before, only the author saw them.
- The webhooks of an organization get only the events of its own documents.
- PostgreSQL logs a warning for memberships, invitations, favorites and MaxMind keys that the migration could not keep: `docker compose logs postgres | grep "tenant migration"`.

The migration `20261225000005_mail_templates` removes the built-in email templates from the database, because their texts are part of the program now. Templates of organizations stay. If the table has a template that belongs to no organization and did not come with goSign, the migration stops, and the message tells how to find it.

The migration `20261225000006_notification` removes the table `notification`, which no version of goSign has written to. If it has rows, the migration stops and changes nothing.

The migration `20261225000008_geolocation_url` removes the built-in download address of the GeoLite2 database, `https://git.io/GeoLite2-City.mmdb`. If you did not enter your own URL or a MaxMind license key, the database is no longer updated. Enter one of them under `/settings/geolocation`.

The case of letters no longer matters in the email address of a user. If two users have addresses that differ only in the case, the migration `20261225000001_user_email_case` stops and names them, and the server does not start. Change or delete all but one in the database and start again.

Programs that use the API have to change these addresses. The old ones answer 404.

| Old address | New address |
| --- | --- |
| `/drive/pages/...`, `/drive/signed/...`, `/drive/uploads/...` | Nothing. A template has the addresses of the pictures of its pages, and `GET /v1/documents/:id/file` gives the finished PDF |
| `/v1/company` | `/v1/organizations` |
| `/v1/company/:id` | `/v1/organizations/:id`, only for the current organization |
| `POST /v1/company/:id/switch` | `POST /v1/organizations/:id/switch`, now for every member |
| `POST /v1/company/switch` | Switch to the personal organization by its id |
| `/v1/company/:id/members` | `/v1/members` |
| `PUT /v1/company/:id/members/:member_id/role` | `PUT /v1/members/:member_id` |
| `DELETE /v1/company/:id/members/:member_id` | `DELETE /v1/members/:member_id` |
| `POST /v1/company/:id/members/invite` | `POST /v1/members/invitations` |
| `/v1/company/:id/invitations` | `/v1/members/invitations` |
| `/v1/company/:id/invitations/:invitation_id` | `/v1/members/invitations/:invitation_id` |
| `GET /v1/settings` | `GET /v1/server/settings` |
| `/v1/settings/email`, `/sms`, `/storage`, `/geolocation` and the addresses below them | The same under `/v1/server/settings`. Only `/v1/settings/email/templates` stays |
| `GET /v1/invitations/:token` | `POST /v1/invitations/preview` with `token` in the body |
| `POST /v1/invitations/:token/accept` | `POST /v1/invitations/accept` with `token` in the body |
| `GET /v1/auth/verify-email?token=` | `POST /v1/auth/verify-email` with `token` in the body |
| `PUT /v1/settings/i18n/user/locale` | `PATCH /v1/users/me` |
| `PUT /v1/settings/i18n/account/locale` | `PUT /v1/organizations/:id` |
| `GET /v1/templates/search` | `GET /v1/templates` |
| `GET /v1/templates/favorites` | `GET /v1/templates?favorites=true` |
| `POST /v1/templates/empty` | `POST /v1/templates` |
| `POST /v1/templates/clone` | `POST /v1/templates/:id/copy` |
| `host`, `port`, `username` and `password` in `PUT /v1/server/settings/email` | `smtp_host`, `smtp_port`, `smtp_user` and `smtp_pass`. The old names have no effect |
| `POST /v1/settings/email/templates`, `PUT` and `DELETE /v1/settings/email/templates/:id` | `PUT` and `DELETE /v1/settings/email/templates/:name?locale=` |
| `GET /v1/submissions`, `GET /v1/submissions/:id` | `GET /v1/documents`, `GET /v1/documents/:id` |
| `POST /v1/submissions` | `POST /v1/documents` |
| `PUT` and `DELETE /v1/submissions/:id` | `PATCH /v1/documents/:id` for a draft, `POST /v1/documents/:id/void` |
| `POST /v1/submissions/send` | `POST /v1/documents/:id/send` |
| `POST /v1/submissions/expire` | `POST /v1/documents/:id/void`, or `expires_at` in the draft |
| `POST /v1/submissions/bulk` | `POST /v1/batches` with a CSV file, then choose its columns and start it |
| `GET /v1/submitters`, `GET /v1/submitters/:id` | `GET /v1/documents/:id/signers` |
| `PUT /v1/submitters/:id` | `PATCH /v1/documents/:id/signers/:signer_id` |
| `POST /v1/submitters/resend` | `POST /v1/documents/:id/remind` |
| `POST` and `DELETE /v1/submitters` | None. The signers are part of the draft |
| `POST /v1/submitters/complete`, `/decline` | None. Only the signer signs or declines, through the link |
| `GET /v1/signing-links`, `/v1/signing-links/:id` | `GET /v1/documents`, `GET /v1/documents/:id`, `GET /v1/documents/:id/events` |
| `POST /v1/signing-links` | `POST /v1/documents` with `"send": true`. Each signer has a `role_id` of the template, a `position` (signers with the same one sign at once, so there is no `signing_mode`) and a `delivery`, `email` or `link`. `POST /v1/documents/:id/signers/:signer_id/link` gives a link |
| `GET /v1/signing-links/:id/document` | `GET /v1/documents/:id/file` |
| `GET /v1/public/sign/:slug`, `POST .../open`, `.../complete`, `.../decline` | The same under [`/v1/sign/:token`](../README.md#signer-no-account-needed). `complete` takes the answers in `values`, not in `fields` |
| `POST /v1/public/sign/:slug/update` | `POST /v1/sign/:token/identify` |
| `GET /v1/public/sign/:slug/document` | `GET /v1/sign/:token/file`. `GET /v1/sign/:token/document` is something else: the pages before signing |
| `GET /v1/public/sign/:slug/certificate` | None. The finished document has this page |

These answers changed:

| Request | Change |
| --- | --- |
| Any object of another organization | 404. A role that is too low gets 403 |
| `GET /v1/users/me` | Has `user`, `organization`, `server_admin` and `mail_ready` instead of one flat object |
| Organizations | Have no `owner_id`. The owners are the members with the role `owner` |
| Invitations | Have no `token`. Only the email has it |
| API keys, webhooks | `account_id` is now `organization_id` |
| `GET /v1/templates` | Has `items` and `next_cursor`. The parameters are `limit` and `cursor`, no longer `page` and `page_size` |
| `PUT /v1/templates/:id` | No longer takes `schema`, `fields` and `submitters`. It takes the whole form in `content` with the `revision` that it was made from, and refuses a form with wrong references with 422 `fields_invalid`. `GET` no longer answers with the three old keys either |
| `DELETE /v1/templates/:id` | Works. Documents that were made from the template still open |
| Webhooks | The events have new names, and `data` has `document_id` in place of `submission_id`. Only the answer to the creation has the secret. `PUT` without `secret` keeps the stored one. The body has an `id`, and the event is sent again after an answer other than 2xx and 410. `X-Webhook-Signature` and `X-Webhook-Delivery` are gone: check the [Standard Webhooks headers](WEBHOOKS.md#check-the-signature) |
| `GET /v1/stats`, `/v1/events` and the finished PDF | Cover the whole organization, also for an API key |
| `GET /v1/settings/email/templates` | All emails in all languages, without `id` and `is_system`. `custom` marks the texts of the organization, `editable` the emails it can change |
| `GET /v1/stats` | Has no `active_templates`. `total_templates` leaves out deleted ones |
| A zero byte in the query or in a JSON body, or a query that is not UTF-8 | 400 |

An API key can create and send documents now. It can no longer manage API keys or members, change the organization, list, create or switch organizations, or use the favorites. Webhooks, API keys and branding are those of the organization the request works in. The header `X-Idempotency-Key` has no effect any more. To repeat `POST /v1/documents` or `POST /v1/templates` safely, send the header `Idempotency-Key`. For 24 hours the same key with the same body, sent by the same user or API key, returns the first answer and creates nothing. `POST /v1/documents` also takes an `id` that you choose. A document from `POST /v1/documents` can be signed for 30 days if the request has no `expires_at` and the organization has not set another time at `/settings/documents`. Send `null` for no deadline.

### Sessions moved to the server

This applies if your code is from before 1 January 2027. The session of a signed-in person is a record in the database now, and the browser keeps its refresh token in a cookie.

- Everybody has to sign in again.
- A program that signs in with a password gets no `refresh_token` in the answer any more. It keeps the cookie, see [Sessions](API_AUTHENTICATION.md#sessions).
- Sign-in works from the address in `GOSIGN_APP_URL`. Behind a proxy, check that it is the address that people open.

### Two-factor authentication and passwords

This applies to the same versions.

- The upgrade stops while a user has two-factor authentication on, see above.
- With two-factor authentication on, `POST /v1/auth/signin` takes no `code`. It answers with a challenge, see [Two-factor authentication](API_AUTHENTICATION.md#two-factor-authentication).
- `POST /v1/auth/2fa/enable` now needs a code, after `POST /v1/auth/2fa/setup`. `POST /v1/auth/2fa/verify` is gone.
- Email addresses of users are stored in lower case.
- A new password cannot be one of the common ones.

### Branding

This applies to the same versions. The old branding settings are not carried over, and the upgrade stops while an organization has some. Enter the [brand](API.md#brand-of-an-organization) again after the upgrade. `GET` and `PUT /v1/settings/branding` take other fields now, and custom domains and custom CSS are gone.

### Sign-in with Google and GitHub

This applies to the same versions. The sign-in with Google and GitHub is gone, and one [OpenID Connect provider](OIDC.md) takes its place. The upgrade stops while an account is linked to Google or GitHub.

## PostgreSQL 17 to 18

Commit `13d6bff` moved the database from PostgreSQL 17 to 18 and changed the volume mount from `/var/lib/postgresql/data` to `/var/lib/postgresql`. PostgreSQL 18 does not open the old files: the container stops with an error and leaves them as they are. Move the data with a dump, in three blocks.

**1. Dump.** This stops the stack, starts PostgreSQL 17 on the old volume and writes `../gosign-pg17.sql`. It does not overwrite an existing dump.

```bash
(
set -e
umask 077 # the dump holds documents and password hashes
docker volume inspect gosign_postgres_data > /dev/null
if [ -e ../gosign-pg17.sql ]; then echo "../gosign-pg17.sql already exists"; exit 1; fi
docker run --rm -v gosign_postgres_data:/old:ro postgres:17-alpine grep -x 17 /old/PG_VERSION
docker compose down
trap 'exit 130' INT
trap 'docker stop gosign-pg17 && docker rm gosign-pg17' EXIT
docker run -d --name gosign-pg17 -v gosign_postgres_data:/var/lib/postgresql/data postgres:17-alpine
for i in $(seq 60); do docker exec gosign-pg17 pg_isready -q -U goSign && break; sleep 1; done
docker exec gosign-pg17 pg_dump -U goSign goSign > ../gosign-pg17.sql.part
grep -q 'PostgreSQL database dump complete' ../gosign-pg17.sql.part
mv ../gosign-pg17.sql.part ../gosign-pg17.sql
echo done
)
```

**2. Copy the old volume and empty it.** The original is deleted only after the copy has been compared with it. If the copy fails, the block removes the incomplete copy and keeps the original, so you can run it again.

```bash
(
set -e
grep -q 'PostgreSQL database dump complete' ../gosign-pg17.sql
docker volume inspect gosign_postgres_data > /dev/null
if docker volume inspect gosign_postgres_data_17 > /dev/null 2>&1; then
  echo "The volume gosign_postgres_data_17 already exists"; exit 1
fi
docker compose down
docker volume create gosign_postgres_data_17
if docker run --rm -v gosign_postgres_data:/old:ro -v gosign_postgres_data_17:/copy postgres:17-alpine \
  sh -c 'grep -qx 17 /old/PG_VERSION && cp -a /old/. /copy/ && diff -r /old /copy'
then
  docker volume rm gosign_postgres_data
else
  docker volume rm gosign_postgres_data_17
  echo "The copy failed, the original volume is unchanged"; exit 1
fi
echo done
)
```

**3. Restore.** The restore is one transaction: if it fails, the new database stays empty and you can run the block again.

```bash
(
set -e
docker compose up -d --wait postgres
docker compose exec -T postgres psql -q -v ON_ERROR_STOP=1 --single-transaction \
  -U goSign -d goSign < ../gosign-pg17.sql > /dev/null
docker compose up -d --remove-orphans
echo done
)
```

Do not start again from block 1 after block 2 has printed `done`: the old data is then in `gosign_postgres_data_17` and in the dump. Sign in and open a few documents. When everything is there, delete both.

A later change of the PostgreSQL major version goes the same way: dump with the old version, start the new one on an empty volume, restore.
