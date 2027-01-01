# goSign

A self-hosted server for filling in and signing PDF documents through a link. The API is written in Go, the web app in SvelteKit.

## Status: before 1.0

goSign is under development. Read this before you put real documents into it:

- The finished PDF is sealed with a self-signed certificate until you load your own, so PDF readers do not know who sealed it. See [The seal](#the-seal-of-a-finished-pdf).

Other limits you will meet:

- The web app sends documents with a deadline and reminders and shows their links and states. To move the deadline of a sent document you need the [API](#documents).
- The text that signers agree to before they sign is a draft. No lawyer has checked it.
- Templates and documents of earlier versions are not carried over, see [Documents of earlier versions](#documents-of-earlier-versions).
- Until the worker has downloaded the Adobe trust lists, the best answer of the PDF verification for a signed file is `untrusted`.
- The PDF verification trusts more than Adobe Acrobat: Adobe limits some certificate authorities to certain certificate policies, and goSign does not apply these limits. It also does not check whether the certificate of the time service of a signature was revoked.
- The PDF verification compares what programs find in a file, and does not read the drawing commands of its pages. A PDF that goSign did not make can look different in two programs although its signature is good. The page with the result says so.

The [roadmap](#roadmap) lists what is planned.

## What works

- Organizations: every user has a personal one and can create more. Members are owners, administrators, members or viewers. Templates, documents, API keys and webhooks belong to one organization, and other organizations get 404 for them. A viewer only reads, and the web app hides what a role does not allow, see [the table of rights](docs/API_AUTHENTICATION.md#principal-and-rights).
- Brand of an organization: its name, logo and color on the signing page, in the emails to signers and on the page of signatures, at `/settings/brand`. See [docs/API.md](docs/API.md#brand-of-an-organization).
- Sign-in: an email address and a password, or [one OpenID Connect provider](docs/OIDC.md) such as Keycloak, Google or Microsoft Entra ID. Two-factor authentication with an app and ten recovery codes. A list of sessions, at `/settings/security`, where any of them can be closed.
- Templates: upload a PDF, place fields on the pages, copy templates, sort them into folders. Field types include signature, initials, text, number, date, checkbox, radio and select.
- Documents: a document keeps its own copy of the template from the moment it is sent. Its deadline is 30 days after it was made, and the signer whose turn it is gets a reminder 3 and 7 days after the invitation and one the day before the deadline. Owners and administrators change these defaults at `/settings/documents`, and each document can have its own. The sender can withdraw a document.
- Signing links: one link per signer, with no account needed. Signers sign one after another or all at the same time, and the server enforces the order. If email is configured, each gets the link when it is their turn.
- Journal: every step of a document is stored with its time, person and IP address. A chain of hashes shows changes that were made in the database, [with limits](docs/API_AUTHENTICATION.md#journal-of-a-document).
- Conditional fields: show, hide, require or disable a field depending on other fields. The page of the signer applies the rules, and the server checks them again when somebody signs. See [docs/CONDITIONAL_FIELDS.md](docs/CONDITIONAL_FIELDS.md).
- Final document: the filled PDF with a page of signer names, emails, times and IP addresses, [sealed with the key of the organization](#the-seal-of-a-finished-pdf). A QR code on that page opens the page where a PDF is checked.
- Verification: anybody can upload a PDF and see whether it was changed after signing, who signed it, and whether the certificates are trusted and not revoked.
- Dashboard with the states of the documents and recent events.
- Webhooks of an organization, signed with HMAC-SHA256, for ten events of documents and signers. See [Webhooks](#webhooks).
- Bulk sending: one template goes to up to 1,000 people of a CSV file, on the page `/documents/import` or [through the API](docs/API.md#bulk-sending-from-csv). One list is sent at a time, and goSign erases the data of its rows after 30 days.
- Export of the documents and templates of an organization as one ZIP, at `/settings/exports` or [through the API](docs/API.md#export-of-the-archive).
- Completion notice with a download link by email, or by SMS through Twilio.
- Users: email verification, password reset, change of the email address and invitations to an organization, once email is configured.
- Interface in 7 languages: English, Russian, Spanish, French, German, Italian and Portuguese. Some screens still have English text only.
- REST API with JWT or API keys, with [limits for requests](docs/API_AUTHENTICATION.md#rate-limiting), also for sign-in, signing links and the other public endpoints.

## Quick start with Docker

No release has been published yet, so build the images first:

```bash
git clone https://github.com/shurco/gosign.git
cd gosign

docker build -t ghcr.io/shurco/gosign-server:latest   -f docker/Dockerfile.server .
docker build -t ghcr.io/shurco/gosign-worker:latest   -f docker/Dockerfile.worker .
docker build -t ghcr.io/shurco/gosign-migrate:latest  -f docker/Dockerfile.migrate .
```

`compose.yaml` uses these image names. After the first release, `docker compose pull` will download them from GitHub Container Registry and replace your local builds.

Create the configuration and replace every `change_me_in_production` in it. `openssl rand -hex 32` makes a suitable value. The PostgreSQL password goes into a URL, so use only letters and digits.

```bash
cp .env.example .env
```

Set `GOSIGN_SECRET_KEY` to the output of `openssl rand -base64 32`. The key encrypts the SMTP password and the other secrets in the database. Keep a copy of it, apart from the database backups: without the key nobody can read the secrets, and [getting out of that](#secrets-that-cannot-be-read) takes manual work.

Start the stack:

```bash
docker compose up -d
```

The web app is at `http://app.localhost`, and the API is on the same address under `/v1`. The stack serves plain HTTP on port 80. For a public server, set `APP_DOMAIN`, put a TLS proxy in front and set `PUBLIC_SCHEME=https`. Then [tell goSign about the proxy](#a-proxy-in-front-of-nginx).

`APP_DOMAIN` is a host name without a port: with a port in it, nginx answers nothing. To use another port, for example 8480, create `compose.override.yaml` (`!override` needs Docker Compose 2.24.4 or newer) and run `docker compose up -d`:

```yaml
services:
  nginx:
    ports: !override
      - 8480:80
  gosign:
    environment:
      GOSIGN_APP_URL: http://app.localhost:8480
      GOSIGN_CORS_ALLOWED_ORIGINS: http://app.localhost:8480
  worker:
    environment:
      GOSIGN_APP_URL: http://app.localhost:8480
```

### A proxy in front of nginx

goSign writes the address of every signer into the signing history. Proxies pass it on in `X-Forwarded-For`, and anyone can send that header, so goSign accepts it only from the proxies it knows. `compose.yaml` names the nginx of the stack. If one more proxy stands in front, all visitors have the address of that proxy until you add it to `.env`:

```bash
GOSIGN_TRUSTED_PROXIES=192.0.2.7
```

Several addresses and subnets are separated by commas. Apply the change:

```bash
docker compose up -d gosign
docker compose restart nginx
```

- The proxy must add the address of its visitor to the end of `X-Forwarded-For` or replace the header with it, as an address without a port.
- goSign warns in the log once after a start if the header comes from an address it does not trust. `sender` in that line is the address of your proxy, or of a visitor who sent the header themselves. Add only addresses you know.
- For a proxy on the same machine, `sender` is usually `10.21.0.1`, the gateway of the Docker network. Before you add it, close port 80 to everyone except the proxy: Docker can show visitors who come to that port directly, over IPv6 for example, with the same address, and they could then forge theirs.
- The import of a large PDF can take almost 5 minutes, and nginx in the stack waits 300 seconds for it. Many proxies give up after 60. Let yours wait 300 seconds for an answer to `POST /v1/templates/from-file`, `/v1/templates/:id/from-file` and `/v1/templates/:id/pages`. If it gives up earlier, the import goes on, and a second try makes a second template. The check of a signed file, `POST /v1/verify/pdf`, can take 100 seconds.

Without a proxy in front, visitors who come over IPv6 can all have the same address in the signing history, `10.21.0.1`, and the log does not warn about it. They also share the [request limits](docs/API_AUTHENTICATION.md#rate-limiting) of one client.

### First user and administrators

While the server has no users, every start writes a setup link into its log:

```bash
docker compose logs gosign | grep 'setup?token='
```

The link ends with `/setup?token=…`. The token creates the first user, who administers the server and needs no email. Without it nobody can register on a new server. The web app has no page for the link yet, so send the token to the API with your own address, email and password:

```bash
curl -sS --fail-with-body http://app.localhost/v1/auth/setup \
  -H "Content-Type: application/json" \
  -d '{"token":"<token>","email":"admin@example.com","password":"<password>","first_name":"Ada","last_name":"Admin"}'
```

After the first user the link stops working and registration is closed: a new person needs an [invitation](docs/API_AUTHENTICATION.md#invitations). A server administrator can [let anybody register](docs/API_AUTHENTICATION.md#who-can-register).

To make another existing user an administrator:

```bash
docker compose exec gosign /app/gosign-server make-admin user@example.com
```

The role applies at once, with no new sign-in. If that user has the web app open, they must reload the page.

### Lost phone

A user with two-factor authentication who has lost the phone, and still has a recovery code:

1. Signs in as usual, presses **Use a recovery code** where the code from the app is asked, and types one.
2. Opens `/settings/security`, presses **Turn off** and enters the password and another recovery code. An account without a password [confirms through the sign-in provider](docs/OIDC.md#two-factor-authentication) first, or sets a password if the provider cannot confirm.
3. Sets up two-factor authentication again with the new phone, and saves the new recovery codes.

With no recovery codes left, whoever runs the server turns it off, after they have made sure that the request comes from that person:

```bash
docker compose exec gosign /app/gosign-server reset-2fa user@example.com
```

The user then signs in without a code. All their sessions end, and they get an email about it. A server administrator who has lost the phone needs the same command.

### Email

The [worker](#what-needs-the-worker) sends the emails. If the mail server is down or refuses the settings, the worker tries again up to six times, the last time 31 to 38 hours after the first attempt. If the server refuses the recipient or the message with a `5xx` answer, there is no second attempt. A server administrator can list the emails that failed for good and send them again, see `/v1/server/jobs` in the [API](#api).

Everyone after the first user has to verify their email address, except a person who signs up with an invitation to that address. Until email is configured, password reset, a change of the email address, invitations to an organization and sign-up without an invitation (where [registration is open](docs/API_AUTHENTICATION.md#who-can-register)) answer `503`.

An administrator enters the SMTP settings at `/settings/smtp`: host, port, encryption, sign-in and sender address. The links in the emails start with `GOSIGN_APP_URL`, which `compose.yaml` builds from `PUBLIC_SCHEME` and `APP_DOMAIN`.

| Encryption | Usual port | What goSign does |
| --- | --- | --- |
| STARTTLS | 587 | Encrypts the connection with STARTTLS. If the server does not offer it, no email is sent. |
| TLS | 465 | Encrypts the connection from the start. |
| None | 25, 1025 | Sends without encryption, for a mail server on the same machine or network. A password is refused. |

With STARTTLS and TLS the server needs a certificate that the system trusts. **Automatic** sign-in uses PLAIN or LOGIN, whichever the server offers. **No sign-in** deletes the saved password.

The texts of the emails come with goSign in 7 languages. An organization can replace the invitation, the reminder, the notices about a completed, declined or expired document and their common frame at `/settings/emails`. See [docs/MULTILINGUAL.md](docs/MULTILINGUAL.md#emails).

**Send test email** uses the values in the form, saved or not. If it fails, the page shows the step that failed and the answer of the mail server.

An empty password field means the saved password, in a test and when you save. The saved password is only for the saved host and port. If you change one of them, enter the password again.

### Webhooks

A webhook gets the events that you choose: documents created, sent, completed, sealed, declined, expired and voided, and signers who opened, signed or declined. goSign signs each request as [Standard Webhooks](https://github.com/standard-webhooks/standard-webhooks) describes, tries ten times over about 75 hours, and keeps a log of deliveries for 30 days. Change webhooks and read the log at `/settings/webhooks`. [docs/WEBHOOKS.md](docs/WEBHOOKS.md) has the events, the retries, the API and receivers in Go, Node and Python.

A webhook cannot go to an address in the internal network unless [`GOSIGN_ALLOWED_PRIVATE_NETS`](#configuration) has it. If it is set, the log keeps no answers of receivers, so that administrators of an organization cannot read what hosts of your internal network answer. A worker runs at most two slow jobs at a time for all organizations together: webhook deliveries, and no more than one of the two is a finished PDF. So receivers that do not answer delay the webhooks of others and the finished PDFs. Beside them a worker sends the rows of bulk sends one at a time, and builds one export at a time. More worker replicas help.

### Secrets in the database

`GOSIGN_SECRET_KEY` encrypts these values with AES-256-GCM:

- the SMTP password, the Twilio token, the secret key of the storage and the MaxMind license key
- the client secret of the sign-in provider
- the secrets of the webhooks
- the two-factor secrets of the users
- the private keys that seal finished PDFs, and the password of the time service

Passwords of users, recovery codes, API keys, the refresh tokens of sessions, and the tokens in the links for signing, email verification, password reset, a change of the email address and invitations to an organization are stored only as hashes. goSign calculates the token of a signing link from `GOSIGN_SECRET_KEY`, so whoever has this key and the database can make the links.

The rest is not encrypted: names, addresses, what signers filled in and the waiting webhooks in the database, and the [files](#files-and-backups) on the disk or in S3. Whoever has a backup can read them.

goSign has no command that changes the key. With a new key you go through the steps for a lost one below.

### Secrets that cannot be read

goSign cannot read a secret if the key is lost, or if the secret was stored before goSign encrypted them. The log names the table and the record.

If you have the old key, set it in `.env` and start the server and the worker again. If the key is lost, put a new one into `.env` and delete the record that goSign checks the key with:

```bash
docker compose exec -T postgres psql -U goSign -d goSign <<'SQL'
DELETE FROM setting WHERE key = 'secret_key_check';
SQL
docker compose up -d gosign worker
```

Codes from the apps of users with two-factor authentication stop working, and so do their recovery codes. Turn it off for them, one user at a time, with the [command for a lost phone](#lost-phone), and make sure first that the request comes from that person. If every administrator uses it, begin with one of them.

Signing links that were sent before still work with a new key. The next email to a signer, or `POST /v1/documents/:id/signers/:signer_id/link`, makes a new link, and the old one stops working.

PDFs that are already sealed stay valid, but three things can stop new ones. If the [time service](docs/API_AUTHENTICATION.md#time-service) has a password, no organization can seal until a server administrator enters it again with `PUT /v1/server/settings/tsa`. If the files are in S3, goSign can neither read nor store a PDF until the administrator enters the secret key of the storage again. An organization that has a signing key from before seals nothing until an owner or administrator [makes or loads a new one](docs/API_AUTHENTICATION.md#signing-keys). When all this is done, `POST /v1/documents/:id/seal` makes the PDFs that failed in the meantime.

After that an administrator enters the SMTP password, the Twilio token, the storage key, the MaxMind key and the client secret of the [sign-in provider](docs/OIDC.md) again under `/settings`. Until then sign-in through the provider fails, and an administrator signs in with a password. Each organization replaces the secrets of its [webhooks](#webhooks): delete the webhook and create it again, or send `PUT /v1/settings/webhooks/:id` with the secret. A new webhook does not get the events that waited. To send them, keep the old one, enter its secret and retry the dead `webhook.deliver` jobs with `POST /v1/server/jobs/:id/retry`.

### Services

| Service | Image | Purpose |
| --- | --- | --- |
| `gosign` | `ghcr.io/shurco/gosign-server` | Web app and HTTP API |
| `worker` | `ghcr.io/shurco/gosign-worker` | Finished PDFs, emails, SMS, webhooks and background maintenance |
| `migrate` | `ghcr.io/shurco/gosign-migrate` | Applies the database migrations and exits |
| `nginx` | `nginx:alpine` | Passes the domain to `gosign`, port 80 |
| `postgres` | `postgres:18-alpine` | Database |
| `redis` | `redis:7-alpine` | Counters of the request limits and short-lived secrets of the sign-in |

Migrations run on every start. To run them by hand:

```bash
docker compose run --rm migrate                       # up
GOOSE_COMMAND=status docker compose run --rm migrate  # status
```

### What needs the worker

- All emails, SMS and webhooks, except the test buttons of the settings. The server puts them into a queue in PostgreSQL and the worker sends them. While no worker runs they wait there, and nobody sees an error: sign-up and invitations look successful, but no email comes. `/health` then answers `"jobs": "delayed"` after a minute.
- The finished PDF of a completed document. The worker makes it after the last signature, usually within seconds, and then sends the emails about it. If that fails, it tries again as often as for an [email](#email). After the last attempt the journal has [`document.seal_failed`](docs/API_AUTHENTICATION.md#the-finished-pdf).
- The location of a signer. The page with the list of signers leaves it out if the worker does not answer.
- The Adobe trust lists and the GeoLite2 database, which the worker downloads.

Signing, the web app and the rest of the API work without it, but a completed document has no PDF until a worker runs. The queue sends a message at least once: if a worker is killed right after sending, the message can go out twice.

For more messages at a time, start more replicas with `docker compose up -d --scale worker=3`.

### The seal of a finished PDF

The worker seals every finished PDF with the key of the organization, at level PAdES B-B. With a time service it is B-T: the service confirms when the file was sealed. There is none by default. A server administrator enters its address with `PUT /v1/server/settings/tsa`.

When an organization seals its first document, goSign makes a key with a self-signed certificate. Adobe Acrobat then says that the identity of the signer is unknown and that the file has not been changed. To seal with a certificate of your own, load it as a PKCS#12 file. The web app has no page for keys or for the time service yet, see [Signing keys](docs/API_AUTHENTICATION.md#signing-keys).

### Files and backups

Uploaded PDFs, the pictures of their pages and the finished PDFs are in the folder `lc_files`, in `compose.yaml` the volume `gosign_files`. A server administrator can send new files to S3 at `/settings/storage` instead.

The database refers to these files, so back up both together. The first block under [Upgrading](#upgrading) dumps the database and packs `lc_files`, and [Back to the version before](#back-to-the-version-before) restores both. That block does not copy an S3 bucket, so copy it yourself. It is written for an upgrade. For a backup alone, move `../gosign-backup/env`, which holds `GOSIGN_SECRET_KEY`, to another place, and start the two services again with `docker compose start gosign worker`.

Keep `GOSIGN_SECRET_KEY` apart from the backups. It opens the private keys in the database. Without it the finished PDFs stay valid, but these keys [cannot seal anything new](#secrets-that-cannot-be-read).

### Limits for PDF files

goSign processes PDF files with PDFium in a WebAssembly sandbox that cannot read the disk of the server. One file may have:

| Limit | Value |
| --- | --- |
| Size | 50 MB |
| Pages of a template | 500 |
| Files of all pages of a template together | 40 MB |
| Longest side of a page | 14,400 points (200 inches) |
| Picture of a page | 2,500 pixels on the longest side, a larger page gets a lower resolution |
| Pictures of all pages of one file together | 1 GB. A page full of text takes about 0.8 MB |
| Processing time | 60 seconds for one step of the work, 280 seconds for a whole upload with its wait |
| Memory of PDFium | 512 MB |

While a file is imported, its pictures wait in the folder `lc_files`, also with S3. Keep 1 GB free there on top of the files themselves.

goSign refuses a file that is encrypted or has restrictions, also when it opens without a password. It also refuses a file that is already signed, has an XFA form or hidden layers, has scripts, actions or attached files inside its pages, has a form value that the page does not show, or has damaged pictures, fonts or texts that programs show in different ways. Links in a file stop working after the upload, and letters in a font that is not in the file can be missing from the pages. The editor warns about both. The server and the worker process one file at a time each, and another upload waits for its turn. Each of them needs up to 512 MB for that file on top of its own memory, so give each container 1 GB. The images and `compose.yaml` set `GOMEMLIMIT=350MiB`, which keeps that other memory small.

Up to four uploads to templates wait, each for at most 2 minutes. The server answers `503` to a fifth one, and to one whose wait is over. The page that checks signatures shares that turn with the uploads: four of its files can be there at once, one of each client, and the server answers `429` to the next one. A finished PDF has at most 50 MB and 600 pages, with the page of signatures. Large pictures that signers put into many places can pass these limits. goSign finds that out only after everybody has signed: the document gets no PDF, and its journal has `document.seal_failed` with the reason `too_large`.

The limits are in the code and have no setting.

## Upgrading

The commands below assume the names from `.env.example`: project `gosign`, database and user `goSign`. Each block prints `done` at the end. If you do not see it, the block stopped at an error: solve that before you go on to the next block.

Stop the server and the worker, and make a backup:

```bash
(
set -e
docker compose stop gosign worker
mkdir ../gosign-backup
cp .env ../gosign-backup/env
docker compose exec -T postgres pg_dump -U goSign goSign > ../gosign-backup/gosign.sql
grep -q 'PostgreSQL database dump complete' ../gosign-backup/gosign.sql
docker compose run -T --rm --no-deps --user root --entrypoint sh gosign \
  -c 'cd /app && tar -cz lc_*' > ../gosign-backup/files.tar.gz
tar -tzf ../gosign-backup/files.tar.gz > /dev/null
echo done
)
```

Installations from before commit `8ab70b7` have no `worker` service. Leave the word `worker` out there, or the first command fails.

If this block stops at an error, `docker compose start gosign worker` brings the old version back (without `worker` in those installations).

Get the new code and build the images as in the quick start. Go through the sections below that apply to you, and then start the new version. The migrations run first, and the server waits for them:

```bash
docker compose up -d --remove-orphans
docker compose restart nginx
```

nginx keeps the old container addresses until it restarts, and may answer `502` before that.

`--remove-orphans` removes the containers of services that are no longer in `compose.yaml`, such as MinIO. Their volumes stay. goSign keeps documents in its own volumes, not in MinIO.

The server now serves the web app itself, on the address in `GOSIGN_APP_URL`. There is no `frontend` service any more, and `--remove-orphans` removes its container. The separate address of the API is gone too: remove `API_DOMAIN` from `.env`, and change the programs that call the API to the address of the web app.

The server and the worker now keep files in the volume `gosign_files`, at `/app/lc_files`, and the backup command above takes it. goSign no longer uses the volumes `gosign_lc_pages`, `gosign_lc_signed`, `gosign_lc_uploads`, `gosign_lc_tmp` and `gosign_assets` of earlier versions, and does not delete them. When you are sure that you will not go back, remove them by hand:

```bash
docker volume rm gosign_gosign_lc_pages gosign_gosign_lc_signed gosign_gosign_lc_uploads gosign_gosign_lc_tmp gosign_gosign_assets
```

`GOSIGN_JWT_SECRET` must be set in `.env`. Compose stops with an error without it.

`GOSIGN_SECRET_KEY` must be set too, see the [configuration](#configuration). goSign does not use the [secrets](#secrets-in-the-database) that were stored without encryption. After the upgrade, enter those of the server again and create the [webhooks](#webhooks) again, or send their secrets with `PUT /v1/settings/webhooks/:id`. Users with two-factor authentication must turn it off before the upgrade and on again after it: the migration stops while somebody has it on. Links for password reset, email verification and invitations to an organization that were sent before stop working. Send the invitations again.

When you enter the SMTP password, check the encryption and the sign-in on the same page. Settings from before this choice existed count as STARTTLS with PLAIN.

The copy of `.env` in the backup above was made before you added the key, so save the key separately. Later copies of `.env` contain it: do not keep them together with a dump of the database.

The server and the worker do not start without `GOSIGN_APP_URL`. `compose.yaml` sets it.

The worker is no longer optional, because it [sends all emails, SMS and webhooks](#what-needs-the-worker). Webhooks to internal addresses fail until you set [`GOSIGN_ALLOWED_PRIVATE_NETS`](#configuration), and a webhook that fails for three days is disabled. [docs/WEBHOOKS.md](docs/WEBHOOKS.md#delivery) tells how to enable it again.

If you do not use our `compose.yaml` and nginx template, change your own setup too:

- Give the server and the worker the same files folder, `lc_files` next to the program. In containers that is one volume for both, writable for the user `gosign`.
- Give each of them 1 GB of memory, see [Limits for PDF files](#limits-for-pdf-files).
- Start the worker with the same `GOSIGN_JWT_SECRET`, `GOSIGN_SECRET_KEY`, `GOSIGN_POSTGRES_URL`, `GOSIGN_APP_URL` and `GOSIGN_ALLOWED_PRIVATE_NETS` as the server.
- Send everything on your domain to the server, which has the web app and the API. Do not add `X-Frame-Options`, `Content-Security-Policy` or `Referrer-Policy` in the proxy: the server sets them for each page.
- If you build the server without our Dockerfile, build the web app first, see [Development](#development).
- Set `GOSIGN_TRUSTED_PROXIES` to the address of your proxy, see [A proxy in front of nginx](#a-proxy-in-front-of-nginx). Otherwise every signer has the address of the proxy in the signing history, and all visitors share one [request limit](docs/API_AUTHENTICATION.md#rate-limiting).
- Keep signing links out of the access log of your proxy: whoever reads one can open the document. `docker/nginx/default.conf.template` shows how with `map` and `log_format`.
- Let your proxy wait 300 seconds for the answer to an upload of a PDF, see [A proxy in front of nginx](#a-proxy-in-front-of-nginx).

Only administrators can open the server settings now. An installation that already has users does not get an administrator automatically, so use [`make-admin`](#first-user-and-administrators).

### Documents of earlier versions

Data of versions before 1.0 is not carried over. If your code is from before 30 December 2026 and the database has templates, documents or their history, a migration stops and names the table and the number of rows. `20261230000002_drop_submission` checks the documents and their history (the tables `submission` and `event`). `20261230000005_drop_storage` checks templates, documents and stored files (`template`, `document` and `storage_attachment`), because their pages are in folders that goSign no longer reads. `20261231000001_template_content` checks templates, also those of a development database from 30 or 31 December 2026: they are stored in a new shape, and old ones are not translated. For example:

```text
submission has 12 rows. Data of versions before 1.0 is not carried over. Nothing was deleted.
To keep it, restore the backup and run the old version. To go on, start with an empty database.
```

The migration that stops deletes nothing, and the server does not start. The migrations before it have already run, so the old version may not work with this database either. You have two ways:

- Keep the data: [go back to the version before](#back-to-the-version-before) with the backup from the first block.
- Start with an empty database. The commands delete everything in it, the users and the templates too, and the files. A [setup link](#first-user-and-administrators) creates the administrator again. The volumes of the old version that `compose.yaml` no longer names stay until you remove them, see [Upgrading](#upgrading).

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

Then delete them, start again and create them with the [new events](docs/WEBHOOKS.md#events). The other webhooks stay:

```bash
docker compose exec -T postgres psql -U goSign -d goSign <<'SQL'
DELETE FROM webhook WHERE events::text LIKE '%"submission.%' OR events::text LIKE '%"submitter.%';
SQL
docker compose up -d
```

### Accounts became organizations

This applies if your code is from before 25 December 2026. The migration turns every account into an organization and gives every user a personal one. Templates, webhooks and API keys stay. The server and the worker must not run during the migration, so do not skip the first block above. It takes seconds in a usual installation.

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
| `GET /v1/public/sign/:slug`, `POST .../open`, `.../complete`, `.../decline` | The same under [`/v1/sign/:token`](#signer-no-account-needed). `complete` takes the answers in `values`, not in `fields` |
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
| Webhooks | The events have new names, and `data` has `document_id` in place of `submission_id`. Only the answer to the creation has the secret. `PUT` without `secret` keeps the stored one. The body has an `id`, and the event is sent again after an answer other than 2xx and 410. `X-Webhook-Signature` and `X-Webhook-Delivery` are gone: check the [Standard Webhooks headers](docs/WEBHOOKS.md#check-the-signature) |
| `GET /v1/stats`, `/v1/events` and the finished PDF | Cover the whole organization, also for an API key |
| `GET /v1/settings/email/templates` | All emails in all languages, without `id` and `is_system`. `custom` marks the texts of the organization, `editable` the emails it can change |
| `GET /v1/stats` | Has no `active_templates`. `total_templates` leaves out deleted ones |
| A zero byte in the query or in a JSON body, or a query that is not UTF-8 | 400 |

An API key can create and send documents now. It can no longer manage API keys or members, change the organization, list, create or switch organizations, or use the favorites. Webhooks, API keys and branding are those of the organization the request works in. The header `X-Idempotency-Key` has no effect any more. To repeat `POST /v1/documents` or `POST /v1/templates` safely, send the header `Idempotency-Key`. For 24 hours the same key with the same body, sent by the same user or API key, returns the first answer and creates nothing. `POST /v1/documents` also takes an `id` that you choose. A document from `POST /v1/documents` can be signed for 30 days if the request has no `expires_at` and the organization has not set another time at `/settings/documents`. Send `null` for no deadline.

### Sessions moved to the server

This applies if your code is from before 1 January 2027. The session of a signed-in person is a record in the database now, and the browser keeps its refresh token in a cookie.

- Everybody has to sign in again.
- A program that signs in with a password gets no `refresh_token` in the answer any more. It keeps the cookie, see [Sessions](docs/API_AUTHENTICATION.md#sessions).
- Sign-in works from the address in `GOSIGN_APP_URL`. Behind a proxy, check that it is the address that people open.

### Two-factor authentication and passwords

This applies to the same versions.

- The upgrade stops while a user has two-factor authentication on, see above.
- With two-factor authentication on, `POST /v1/auth/signin` takes no `code`. It answers with a challenge, see [Two-factor authentication](docs/API_AUTHENTICATION.md#two-factor-authentication).
- `POST /v1/auth/2fa/enable` now needs a code, after `POST /v1/auth/2fa/setup`. `POST /v1/auth/2fa/verify` is gone.
- Email addresses of users are stored in lower case.
- A new password cannot be one of the common ones.

### Branding

This applies to the same versions. The old branding settings are not carried over, and the upgrade stops while an organization has some. Enter the [brand](docs/API.md#brand-of-an-organization) again after the upgrade. `GET` and `PUT /v1/settings/branding` take other fields now, and custom domains and custom CSS are gone.

### Sign-in with Google and GitHub

This applies to the same versions. The sign-in with Google and GitHub is gone, and one [OpenID Connect provider](docs/OIDC.md) takes its place. The upgrade stops while an account is linked to Google or GitHub.

### Back to the version before

An old version cannot work with the new database, so go back with the backup from the first block. Everything that happened after the upgrade is lost. The steps are for a backup of PostgreSQL 18.

Get the old code and build its images. The next block overwrites `.env`, so save `GOSIGN_SECRET_KEY` from it first: you need the key for the next upgrade and for every dump of the new version. Then restore the settings, the database and the files:

```bash
(
set -e
grep -q 'PostgreSQL database dump complete' ../gosign-backup/gosign.sql
tar -tzf ../gosign-backup/files.tar.gz > /dev/null
cp ../gosign-backup/env .env
docker compose stop gosign worker
docker compose up -d --wait postgres
docker compose exec -T postgres dropdb -U goSign --force goSign
docker compose exec -T postgres createdb -U goSign goSign
docker compose exec -T postgres psql -q -v ON_ERROR_STOP=1 --single-transaction \
  -U goSign -d goSign < ../gosign-backup/gosign.sql > /dev/null
docker compose run -T --rm --no-deps --user root --entrypoint tar gosign \
  -xz -C /app < ../gosign-backup/files.tar.gz
echo done
)
```

Leave the word `worker` out if the old version has no such service. After `done`, start the old version with `docker compose up -d --remove-orphans` and `docker compose restart nginx`.

### PostgreSQL 17 to 18

Commit `13d6bff` moved the database from PostgreSQL 17 to 18 and changed the volume mount from `/var/lib/postgresql/data` to `/var/lib/postgresql`. PostgreSQL 18 does not open the old files: the container stops with an error and leaves them as they are. Move the data with a dump, in three blocks.

**1. Dump.** This stops the stack, starts PostgreSQL 17 on the old volume and writes `../gosign-pg17.sql`. It does not overwrite an existing dump.

```bash
(
set -e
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

### Volumes owned by root

Images built before commit `259da59` ran as root, so root owns the files in their volumes. The current images run as the user `gosign` and cannot write there, so uploads fail. Change the owner once:

```bash
docker compose stop gosign worker
docker compose run --rm --no-deps --user root --entrypoint chown gosign \
  -R gosign:gosign /app/base
docker compose up -d
docker compose restart nginx
```

## Development

You need:

- Go 1.27
- [Bun](https://bun.sh) 1.3
- Docker, for PostgreSQL 18 and Redis 7
- [goose](https://github.com/pressly/goose), for migrations. `./scripts/tools` installs it.
- poppler, only for the tests: `pdftotext`, `pdfimages` and `pdfsig` read the PDFs that goSign writes. Without it these tests are skipped. Install `poppler-utils` with apt or apk, or `poppler` with Homebrew.

### Backend

```bash
cp .env.example .env            # set GOSIGN_SECRET_KEY in it
docker compose -f compose.dev.yaml up -d postgres redis
./scripts/migration up

set -a; . ./.env; set +a        # the binaries do not read .env themselves
go build -o bin/gosign-server ./cmd/server
./bin/gosign-server             # http://localhost:8088
```

The server keeps uploaded and finished files next to its binary, so here they are in `bin/`. With `go run`, that is a temporary folder: set `GOSIGN_DATA_DIR` to an absolute path if you prefer `go run`.

Build the worker with `go build -o bin/gosign-worker ./cmd/worker` and start it with the same environment, if you work on something that [needs it](#what-needs-the-worker).

`compose.dev.yaml` also has Mailpit, which shows the emails at http://localhost:8025 and delivers nothing. In the SMTP settings enter the port 1025, the encryption None and the sign-in None.

### Frontend

```bash
cd web/private
bun install
bun run dev                     # http://localhost:5173
```

The dev server sends `/v1` to `http://localhost:8088`. It serves the pages itself, without the security headers of the server.

### Test data

```bash
./scripts/migration dev up
```

This adds four users for local work. Never load it on a public server.

| User | Password | Role |
| --- | --- | --- |
| `admin@gosign.local` | `admin123` | Administrator |
| `user1@gosign.local` | `user123` | User |
| `user2@gosign.local` | `user234` | User |
| `company@gosign.local` | none, cannot sign in | Administrator |

A migration stops if it would delete data of an earlier version, see [Documents of earlier versions](#documents-of-earlier-versions). Then create the database again. The first command deletes the whole local database and Redis:

```bash
docker compose -f compose.dev.yaml down -v
docker compose -f compose.dev.yaml up -d --wait
./scripts/migration dev up
```

### Checks

```bash
go build ./... && go vet ./...
golangci-lint run
go test ./...

cd web/private
bun run check
bun run lint
bun run test
bun run build
```

The server has the web app built in. For a server with it outside of Docker, copy the build before `go build`, from the root:

```bash
cp -R web/private/dist/. internal/web/dist/
go build ./cmd/server
```

Without this step the server starts and answers the API, and its pages only say how to build the web app. For development use `bun run dev` instead.

Tests that need PostgreSQL on `localhost:5453` or Redis on `127.0.0.1:6390` are skipped without them. This starts both:

```bash
docker compose -f compose.dev.yaml up -d --wait pgtestdb testredis
```

See [docs/TESTING.md](docs/TESTING.md).

### Scripts

| Script | What it does |
| --- | --- |
| `scripts/migration up`, `up1` | Apply all migrations, or one |
| `scripts/migration down`, `down1` | Roll back all migrations, or one |
| `scripts/migration status` | Show the state of the migrations |
| `scripts/migration create` | Create an empty migration file |
| `scripts/migration dev up`, `dev down` | Load the test data, or roll back the whole database and delete the local documents |
| `scripts/tools` | Install goose and tygo |
| `scripts/models` | Generate TypeScript types from the Go models (needs tygo) |
| `scripts/proto` | Generate the gRPC code (needs protoc and its Go plugins) |
| `scripts/key postgres` | Create a self-signed key pair in `docker/core/`. The compose files do not use it. |
| `scripts/kill` | Stop the local server, worker and Vite. Add `backend` or `frontend` to stop only one side. On macOS it does not find Vite. |
| `scripts/clean` | Delete the frontend build and `cmd/server/lc_files`, also the files that you uploaded there (needs Bash 4 or newer) |

## Configuration

The server and the worker read environment variables at startup. SMTP, SMS and geolocation are stored in the database, and administrators edit them under `/settings`.

| Variable | Default | Description |
| --- | --- | --- |
| `GOSIGN_JWT_SECRET` | none, required | Secret for signing JWT |
| `GOSIGN_SECRET_KEY` | none, required | Key that encrypts the secrets in the database, 32 bytes in base64. Make one with `openssl rand -base64 32`. The server and the worker need the same key and do not start with another one |
| `GOSIGN_HTTP_ADDR` | `0.0.0.0:8088` | Address where the server listens, for the web app and the API |
| `GOSIGN_APP_URL` | none, required | Public address of the web app and the API with `http://` or `https://`. Signing links, the links in emails and the QR code of finished PDFs start with it. |
| `GOSIGN_CORS_ALLOWED_ORIGINS` | empty | Allowed origins, separated by commas. Empty allows any origin, but without credentials. |
| `GOSIGN_TRUSTED_PROXIES` | empty | Addresses and subnets of proxies, separated by commas. goSign takes the address of a visitor from `X-Forwarded-For` only if the request comes from one of them. Empty trusts nobody. A wrong value stops the start. `compose.yaml` adds its own nginx, see [A proxy in front of nginx](#a-proxy-in-front-of-nginx) |
| `GOSIGN_ALLOWED_PRIVATE_NETS` | empty | Internal addresses and subnets where webhooks may go, separated by commas, for example `10.0.5.0/24`. By default a webhook cannot go to a private or local address, so it does not reach the server itself or its network. Everyone who manages webhooks can reach what you add. The metadata services of clouds stay closed. The server and the worker need the same value, and a wrong one stops the start |
| `GOSIGN_DEV_MODE` | `false` | For local work. If no origins are set, allow the usual localhost ports. `GOSIGN_APP_URL` is then `http://localhost:5173` by default |
| `GOSIGN_POSTGRES_URL` | `postgres://goSign:postgresPassword@localhost:5432/goSign?pool_max_conns=10` | PostgreSQL connection |
| `GOSIGN_REDIS_ADDRESS` | `localhost:6379` | Redis address |
| `GOSIGN_REDIS_PASSWORD` | `redisPassword` | Redis password |
| `GOSIGN_WORKER_GRPC_ADDR` | `127.0.0.1:8089` | The worker listens here and the server connects to it. Do not expose it to the internet. |
| `GOSIGN_WORKER_GRPC_TOKEN` | value of `GOSIGN_JWT_SECRET` | Token for calls from the server to the worker |
| `GOSIGN_DATA_DIR` | folder of the binary | Where `lc_files` and the GeoLite2 database are |

`compose.yaml` sets most of these itself. In `.env` it reads `GOSIGN_JWT_SECRET`, `GOSIGN_SECRET_KEY`, `GOSIGN_WORKER_GRPC_TOKEN`, `GOSIGN_TRUSTED_PROXIES`, `GOSIGN_ALLOWED_PRIVATE_NETS`, `APP_DOMAIN`, `PUBLIC_SCHEME`, `POSTGRES_USER`, `POSTGRES_DB`, `POSTGRES_PASSWORD` and `REDIS_PASSWORD`.

## API

[docs/API.md](docs/API.md) goes from an empty server to a signed PDF with `curl`. Send `Authorization: Bearer <token>` or `X-API-Key: <key>`. The details are in [docs/API_AUTHENTICATION.md](docs/API_AUTHENTICATION.md). Who may use an address depends on the role in the organization, see [the table of rights](docs/API_AUTHENTICATION.md#principal-and-rights). An id of another organization answers 404.

The tables leave out the routes of [sign-in through OIDC](docs/OIDC.md).

### Users

| Method | Path | Description |
| --- | --- | --- |
| POST | `/v1/auth/setup` | Create the administrator of a server without users, with the token of the [setup link](#first-user-and-administrators) |
| POST | `/v1/auth/signup` | Register with an invitation, or without one where [registration is open](docs/API_AUTHENTICATION.md#who-can-register) |
| POST | `/v1/auth/signin` | Sign in, returns an access token and sets the [cookie of the session](docs/API_AUTHENTICATION.md#sessions) |
| POST | `/v1/auth/refresh` | Renew the session of the cookie |
| POST | `/v1/auth/signout` | Close the session of the cookie |
| POST | `/v1/auth/verify-email` | Confirm the email address with the token from the link |
| POST | `/v1/auth/change-email` | Use the new email address, with the token from the link |
| POST | `/v1/auth/password/forgot` | Send a password reset link |
| POST | `/v1/auth/password/reset` | Set a new password |
| GET | `/v1/users/me` | Current user, current organization with the role in it, the `permissions` of that role, and whether the user is a server administrator |
| PATCH | `/v1/users/me` | Change the first name, last name or language |
| POST | `/v1/users/me/email` | Send a link to a new email address. Needs the password |
| POST | `/v1/users/me/password` | Change the own password, closes the other sessions |
| GET | `/v1/users/me/sessions` | The [sessions](docs/API_AUTHENTICATION.md#list-and-close-sessions) of the own account |
| DELETE | `/v1/users/me/sessions`, `/v1/users/me/sessions/:id` | Close the other sessions, or one |
| POST | `/v1/auth/2fa/setup`, `/enable`, `/disable` | Two-factor authentication: get a secret, turn it on with the first code, turn it off |
| POST | `/v1/auth/2fa/recovery-codes` | Replace the recovery codes |
| POST | `/v1/auth/2fa/challenge` | Finish a sign-in with a code from the app or a recovery code |

### Organizations

| Method | Path | Description |
| --- | --- | --- |
| GET, POST | `/v1/organizations` | List the organizations of the user, or create one |
| POST | `/v1/organizations/:id/switch` | Work in another organization, returns an access token for it |
| GET, PUT, DELETE | `/v1/organizations/:id` | Read, change or delete the current organization. Any other id answers 404 |
| GET | `/v1/members` | Members of the current organization |
| PUT, DELETE | `/v1/members/:id` | Change the role of a member, or remove another member |
| POST | `/v1/members/leave`, `/v1/members/transfer` | [Leave the organization, or hand it over](docs/API_AUTHENTICATION.md#leaving-and-handing-over) |
| GET, POST | `/v1/members/invitations` | Open invitations of the current organization, or email a new one |
| DELETE | `/v1/members/invitations/:id` | Revoke an invitation |
| POST | `/v1/invitations/preview` | What the invitation is for, without login |
| POST | `/v1/invitations/accept` | Enter the organization, returns an access token for it |

### Templates

| Method | Path | Description |
| --- | --- | --- |
| GET | `/v1/templates` | List and search templates. `usage_count` is the number of documents made from each. Filters: `query`, `category`, `tags`, `favorites=true`. `limit` (20, at most 100) and `cursor` give the next part |
| POST | `/v1/templates` | Create a template without pages |
| POST | `/v1/templates/from-file` | Create a template from a PDF: a multipart form with `file` and `name` |
| POST | `/v1/templates/:id/from-file` | Set the pages of a template from the PDF in the form field `file`, or add them with `append=true` |
| POST | `/v1/templates/:id/pages` | Upload a PDF in the form field `file` and get its pages. The next update adds them to the template |
| GET | `/v1/templates/:id` | Get a template: its form in `content`, its `revision` and the pictures of the pages |
| PUT | `/v1/templates/:id` | Update a template. A new form in `content` needs the `revision` that it was made from: 409 `template_changed` means that somebody else has changed it |
| DELETE | `/v1/templates/:id` | Delete a template. Documents that were made from it still open |
| POST | `/v1/templates/:id/copy` | Copy a template with its pages |
| PUT | `/v1/templates/:id/move` | Move a template to a folder |
| POST | `/v1/templates/favorites` | Add a template to your favorites |
| DELETE | `/v1/templates/favorites/:template_id` | Remove it from your favorites |
| POST | `/v1/templates/:id/conditions/validate` | Check conditional rules |
| GET, POST | `/v1/templates/folders` | List or create folders |
| PUT, DELETE | `/v1/templates/folders/:folder_id` | Rename a folder, or delete it and move its templates to the root |

### Documents

| Method | Path | Description |
| --- | --- | --- |
| GET | `/v1/files/:id?variant=preview` | A picture of a page, `preview` or `thumb`. It needs a sign-in in the organization of the page, or the `exp` and `sig` of a signed address |
| GET | `/v1/documents` | List documents, the newest first. `group` is `mine` (it is your turn to sign), `others`, `draft` or `archive`, `q` searches titles and signers. `limit` (20, at most 100) and `cursor` give the next part, `counts` has the size of each group |
| POST | `/v1/documents` | Create a draft from `template_id` or `form`. With `"send": true` it is sent at once. `expires_at` is the deadline: without it the default of the organization applies, and `null` means none. `reminder_days` are the days after the invitation for a reminder, `[]` for none. If you choose the `id`, a UUID, a repeated request returns the document of the first one. A `form` can have 500 pages, 500 fields and 10 signers. A field can have a name of 100 characters, 500 places, 500 options, 20 rules and 100 conditions, and a place 40 cells. A form over a limit gets `422` `fields_invalid`, a request over 4 MB gets `413` |
| GET, PATCH | `/v1/documents/:id` | Read a document, or change a draft. A sent document takes only `expires_at` (in the future, or `null`), `reminder_days`, `external_id` and `metadata`. `409` `draft_changed` if somebody has changed it at the same moment. A change has the limits of `POST /v1/documents` |
| POST | `/v1/documents/:id/send` | Send a draft. From then on a change of the template has no effect on it |
| POST | `/v1/documents/:id/void` | Withdraw a document. Needs a `reason` once it is sent |
| POST | `/v1/documents/:id/remind` | Email the link again to `signer_ids`, or to everybody whose turn it is and who gets emails. An automatic reminder is left out if the signer got an email less than a day before |
| GET | `/v1/documents/:id/file` | Finished PDF, or `409` until everybody has signed and the worker has made it |
| POST | `/v1/documents/:id/seal` | Let the worker make the finished PDF again after `document.seal_failed`, or end the pause before its next try |
| GET | `/v1/documents/:id/events` | Journal of the document, and whether it still fits the document |
| GET | `/v1/documents/:id/signers` | Signers and their states |
| PATCH | `/v1/documents/:id/signers/:signer_id` | Correct the name and the email address of a signer. The old link stops working. A signer with `"delivery": "link"` gets no email with the new one: fetch it with `/link` and pass it on |
| POST | `/v1/documents/:id/signers/:signer_id/link` | Get the link of a signer. The journal keeps who asked for it |

### Signer, no account needed

The token is the last part of the link of a signer of `/v1/documents`. An unknown one gives the same `404` everywhere. In place of an answer a signer can get `409` (`not_your_turn`, `already_signed`, `completed`, `declined`) or `410` (`expired`, `voided`). A request over 6 MB gets `413`.

| Method | Path | Description |
| --- | --- | --- |
| GET | `/v1/sign/:token` | The document as this signer sees it, always with the [`brand`](docs/API.md#brand-of-an-organization) of the organization. Before their turn only the title and the sender, after the end also their name and the date. Changes nothing |
| GET | `/v1/sign/:token/logo` | The logo of the organization, or `404` |
| POST | `/v1/sign/:token/open` | Mark the document as opened |
| PUT | `/v1/sign/:token/draft` | Save the answers so far, `{"values": {"<field id>": ...}}` |
| POST | `/v1/sign/:token/identify` | Set `name` and `email` if the sender did not know both. A new address gets the link if email is configured |
| POST | `/v1/sign/:token/complete` | Sign with `values` and `consent`, the `version` and `locale` of the text that the signer saw. `422` names the wrong fields in `data.fields` |
| POST | `/v1/sign/:token/decline` | Decline to sign, `reason` is optional. Closes the document for everybody |
| GET | `/v1/sign/:token/file` | Finished PDF, or `409` until everybody has signed |
| GET | `/v1/sign/:token/document` | The pages of the document as a PDF, with the values of the read-only fields and without answers and signatures. The date of signing is empty. Only in the turn of the signer. One request of a link at a time. `429` for a second one, or if the server is busy with other files |

### Integrations and server

Bulk sends (`/v1/batches`) and exports (`/v1/exports`) are described in [docs/API.md](docs/API.md), the delivery log of webhooks in [docs/WEBHOOKS.md](docs/WEBHOOKS.md#manage-webhooks).

| Method | Path | Description |
| --- | --- | --- |
| GET, POST | `/v1/settings/api` | List or create API keys |
| PATCH, DELETE | `/v1/settings/api/:id` | Enable, disable or delete an API key |
| GET, POST | `/v1/settings/webhooks` | List or create webhooks. Only the answer to the creation has the secret |
| GET, PUT, DELETE | `/v1/settings/webhooks/:id` | Read, change or delete a webhook. `secret_set` tells whether it has a secret |
| GET, PUT | `/v1/settings/documents` | `expire_days` (0 for no deadline) and `reminder_days` of new documents. Owners and administrators change them |
| GET, PUT | `/v1/settings/branding` | The [brand of the organization](docs/API.md#brand-of-an-organization). Owners and administrators change it |
| PUT, DELETE | `/v1/settings/branding/logo` | Set or delete its logo |
| GET | `/v1/settings/email/templates` | All emails in all languages |
| GET | `/v1/settings/email/templates/:name?locale=` | One email in one language |
| PUT, DELETE | `/v1/settings/email/templates/:name?locale=` | Replace the text of `base`, `invitation`, `reminder`, `completed`, `declined` or `expired` in one language, or go back to the built-in one |
| GET | `/v1/settings/i18n/locales` | Languages of the interface and of the signing page |
| GET, PUT | `/v1/settings/embed` | Sites that may show the [signing page in a frame](docs/EMBEDDED_SIGNING.md#allowed-sites). For owners and administrators, not for API keys |
| GET | `/v1/server/settings` | Server settings. This and the addresses below it are for server administrators only |
| GET, PUT | `/v1/server/settings/registration` | [Who can register](docs/API_AUTHENTICATION.md#who-can-register) without an invitation |
| GET | `/v1/server/status` | What works: database, Redis, storage, worker, mail server, signing key, address and clocks. For server administrators only |
| GET, PUT | `/v1/server/settings/oidc` | The [sign-in provider](docs/OIDC.md) |
| POST | `/v1/server/settings/oidc/test` | Read the provider at its address |
| PUT | `/v1/server/settings/email`, `/sms`, `/geolocation` | Change server settings |
| PUT | `/v1/server/settings/storage` | Choose where new files of the file store go: `local` or `s3`. Nothing is moved, and files in S3 are read with the current settings, so copy the objects before you change the bucket |
| POST | `/v1/server/settings/email/test`, `/sms/test`, `/storage/test` | Try the settings |
| DELETE | `/v1/server/settings/geolocation/maxmind-key` | Delete the MaxMind license key |
| POST | `/v1/server/settings/geolocation/download` | Update the GeoLite2 database now |
| GET | `/v1/server/jobs?status=&limit=&offset=` | Emails, SMS, webhooks and finished PDFs that failed for good (`dead`, the default) or that wait and nobody takes (`overdue`), with the reason. For server administrators only |
| POST | `/v1/server/jobs/:id/retry` | Run a dead one again. `409` if it is not dead |
| GET | `/v1/events` | Recent events, `limit` (10, at most 100) and `cursor` give the next part |
| GET | `/v1/stats` | Dashboard counters, without drafts |
| POST | `/v1/verify/pdf` | Check the signatures in a PDF: changes after signing, the certificates, their revocation. For a finished file of this server the answer also names its document |
| GET | `/v1/verify/documents/:id` | State of a document for the QR code on its paper: time of completion, SHA-256 of the finished file, fingerprint of the certificate. No sign-in, no names |
| GET | `/health` | State of the server, the worker and the queue. `jobs` is `ok`, `delayed` if a job is more than a minute late, or `unavailable` |

The server gives the OpenAPI 3.1 description of the public API at `/v1/openapi.json`, without a sign-in. `go run ./scripts/openapi` writes it from the comments of the handlers. The rules for a new route are at the top of [scripts/openapi/main.go](scripts/openapi/main.go).

## Architecture

- `gosign-server` is the HTTP API (Fiber v3). By default it keeps files on its own disk. Run one instance.
- `gosign-worker` [makes the finished PDFs and sends the emails, SMS and webhooks](#what-needs-the-worker) from a queue in PostgreSQL. It also updates the Adobe trust lists once a day and the GeoLite2 database twice a week, and looks up signer locations for the server over gRPC. It downloads GeoLite2 only after an administrator has entered a MaxMind license key or the URL of a copy under `/settings/geolocation`. The URL must lead to a public address. Without either, goSign works but does not show where signers are.
- `web/private` is the web app (Svelte 5, SvelteKit 2, Vite), built to static files.
- PostgreSQL holds the data and the sessions, Redis the counters of the request limits and short-lived secrets such as the one of a 2FA setup. While Redis is down, the limits do not work.

The server and the worker do not run migrations. They stop with an error if the database schema is missing.

```
cmd/server, cmd/worker   entry points
internal/
  authz/                 who sends a request, and the table of rights
  brand/                 how an organization shows itself to signers
  oidc/, twofactor/      sign-in through a provider, codes of two-factor authentication
  session/               sessions of signed-in people
  handlers/              HTTP handlers: api (needs a login) and public
  routes/                route registration
  docform/               the form of a document: fields, rules, checks of the answers
  signing/               documents and their signers: who may do what, the journal, the links
  pdfimport/             uploaded PDFs: checks, pages and their pictures
  sealing/               finished PDFs, signing keys, time service
  files/                 files on the disk or in S3
  secrets/               encryption of the secrets in the database
  queries/               database queries
  mail/, sms/            SMTP with the texts of the emails, and Twilio
  services/              API keys, checks of field values
  jobs/                  the job queue
  worker/, rpc/          worker tasks and the gRPC contract
  trust/                 Adobe trust lists
  config/, middleware/, models/, server/, assets/, testutil/
pkg/
  pdf/                   PDFium in a sandbox, filling of pages, page of signatures, seal, verification
  netguard/              outgoing requests that cannot reach the internal network
  storage/, security/, geolocation/, appdir/, logging/, utils/
web/private/             web app
migrations/              SQL migrations (goose)
fixtures/                test data
docker/                  Dockerfiles and nginx configuration
scripts/                 development scripts
```

## Documentation

- [API: from a PDF to a signed document](docs/API.md)
- [Webhooks](docs/WEBHOOKS.md)
- [API authentication](docs/API_AUTHENTICATION.md)
- [Sign-in through OIDC](docs/OIDC.md)
- [Conditional fields](docs/CONDITIONAL_FIELDS.md)
- [Frontend components](docs/FRONTEND_COMPONENTS.md)
- [OpenAPI description](scripts/openapi/main.go)
- [Testing](docs/TESTING.md)

These describe unfinished features: [embedded signing](docs/EMBEDDED_SIGNING.md), [languages of the signing page](docs/MULTILINGUAL.md).

## Roadmap

None of this works from end to end yet. Some items already have code or endpoints.

- [ ] Issuing and revoking certificates (CRL)
- [ ] Moving the deadline of a sent document in the web app
- [ ] Bulk sending from XLSX
- [ ] Embedded signing with a JavaScript SDK
- [ ] More webhook events
- [ ] White label: own domain, CSS and fonts, and no line "Signed via goSign"
- [ ] 14 languages on the signing page, right-to-left text
- [ ] Calculated fields
- [ ] File storage in Google Cloud Storage and Azure
- [ ] Analytics dashboard
- [ ] External certificate authorities
- [ ] Mobile app
- [ ] eIDAS

## Contributing

Bug reports and ideas are welcome in [issues](https://github.com/shurco/gosign/issues). Outside code is not accepted until there is a contributor license agreement. See [CONTRIBUTING.md](.github/CONTRIBUTING.md).

## License

[GNU General Public License v3.0](LICENSE). Third-party material and its licenses are listed in [THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md).
