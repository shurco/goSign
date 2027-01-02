# Firmisto

A self-hosted server for filling in and signing PDF documents through a link. The API is written in Go, the web app in SvelteKit.

## Status: before 1.0

Firmisto is under development. Read this before you put real documents into it:

- The finished PDF is sealed with a self-signed certificate until you load your own, so PDF readers do not know who sealed it. See [The seal](#the-seal-of-a-finished-pdf).

Other limits you will meet:

- The web app sends documents with a deadline and reminders and shows their links and states. To move the deadline of a sent document you need the [API](#documents).
- The text that signers agree to before they sign is a draft. No lawyer has checked it.
- Until the worker has downloaded the Adobe trust lists, the best answer of the PDF verification for a signed file is `untrusted`.
- The PDF verification trusts more than Adobe Acrobat: Adobe limits some certificate authorities to certain certificate policies, and Firmisto does not apply these limits. It also does not check whether the certificate of the time service of a signature was revoked.
- The PDF verification compares what programs find in a file, and does not read the drawing commands of its pages. A PDF that Firmisto did not make can look different in two programs although its signature is good. The page with the result says so.

The [roadmap](#roadmap) lists what is planned. [Free features](docs/FREE_FEATURES.md) lists what stays free, and [Privacy](docs/PRIVACY.md) every connection that a server makes to other hosts.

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
- Bulk sending: one template goes to up to 1,000 people of a CSV file, on the page `/documents/import` or [through the API](docs/API.md#bulk-sending-from-csv). One list is sent at a time, and Firmisto erases the data of its rows after 30 days.
- Export of the documents and templates of an organization as one ZIP, at `/settings/exports` or [through the API](docs/API.md#export-of-the-archive).
- Completion notice with a download link by email, or by SMS through Twilio.
- Users: email verification, password reset, change of the email address and invitations to an organization, once email is configured.
- Interface in 7 languages: English, Russian, Spanish, French, German, Italian and Portuguese. Some screens still have English text only.
- REST API with JWT or API keys, with [limits for requests](docs/API_AUTHENTICATION.md#rate-limiting), also for sign-in, signing links and the other public endpoints.

## Quick start with Docker

[docs/INSTALL.md](docs/INSTALL.md) goes from a clean machine to a signed PDF. In short, with Docker Compose:

```bash
git clone https://github.com/shurco/firmisto.git
cd firmisto
./scripts/setup           # asks for the address and writes .env with new secrets
GIT_COMMIT=$(git rev-parse --short HEAD) docker compose build  # no release has been published yet
docker compose up -d
```

The web app is at `http://localhost:8088`, and the API is on the same address under `/v1`. Only the machine itself reaches it until you add a proxy: either the Caddy of the `tls` profile, which gets a certificate by itself, or [your own](#a-proxy-in-front-of-firmisto).

### A proxy in front of Firmisto

Point your proxy at port 8088 and set `FIRMISTO_APP_URL` to the public address.

Firmisto writes the address of every signer into the signing history. Proxies pass it on in `X-Forwarded-For`, and anyone can send that header, so Firmisto accepts it only from the proxies it knows. `compose.yaml` names its own Caddy. Add yours to `.env`:

```bash
FIRMISTO_TRUSTED_PROXIES=192.0.2.7
```

Several addresses and subnets are separated by commas. Apply the change with `docker compose up -d`.

- The proxy must add the address of its visitor to the end of `X-Forwarded-For` or replace the header with it, as an address without a port.
- Firmisto warns in the log once after a start if the header comes from an address it does not trust. `sender` in that line is the address of your proxy, or of a visitor who sent the header themselves. Add only addresses you know.
- For a proxy on the same machine, `sender` is usually `10.21.0.1`, the gateway of the Docker network. Keep `FIRMISTO_LISTEN` at its default, `127.0.0.1:8088`, then: Docker can show visitors who come to an open port directly, over IPv6 for example, with the same address, and they could forge theirs.
- The import of a large PDF can take almost 5 minutes. Many proxies give up after 60 seconds. Let yours wait 300 seconds for an answer to `POST /v1/templates/from-file`, `/v1/templates/:id/from-file` and `/v1/templates/:id/pages`. If it gives up earlier, the import goes on, and a second try makes a second template. The check of a signed file, `POST /v1/verify/pdf`, can take 100 seconds.
- Keep signing links out of the access log: whoever reads one can open the document. `docker/Caddyfile` shows which paths carry a token.
- Do not add `X-Frame-Options`, `Content-Security-Policy` or `Referrer-Policy` in the proxy: Firmisto sets them for each page.

Without a proxy that tells the address, visitors who come over IPv6 can all have the same one in the signing history, `10.21.0.1`, and the log does not warn about it. They also share the [request limits](docs/API_AUTHENTICATION.md#rate-limiting) of one client.

### First user and administrators

While the server has no users, every start writes a setup link into its log:

```bash
docker compose logs server | grep 'setup#token='
```

Open the link, which ends with `/setup#token=…`, and create the first user, who administers the server and needs no email. Without the link nobody can register on a new server. A browser does not send the part after `#`, so no proxy can log the token. The same without the web app: [`POST /v1/auth/setup`](docs/API_AUTHENTICATION.md#first-user).

After the first user the link stops working and registration is closed: a new person needs an [invitation](docs/API_AUTHENTICATION.md#invitations). A server administrator can [let anybody register](docs/API_AUTHENTICATION.md#who-can-register).

To make another existing user an administrator:

```bash
docker compose exec server firmisto make-admin user@example.com
```

The role applies at once, with no new sign-in. If that user has the web app open, they must reload the page.

### Lost phone

A user with two-factor authentication who has lost the phone, and still has a recovery code:

1. Signs in as usual, presses **Use a recovery code** where the code from the app is asked, and types one.
2. Opens `/settings/security`, presses **Turn off** and enters the password and another recovery code. An account without a password [confirms through the sign-in provider](docs/OIDC.md#two-factor-authentication) first, or sets a password if the provider cannot confirm.
3. Sets up two-factor authentication again with the new phone, and saves the new recovery codes.

With no recovery codes left, whoever runs the server turns it off, after they have made sure that the request comes from that person:

```bash
docker compose exec server firmisto reset-2fa user@example.com
```

The user then signs in without a code. All their sessions end, and they get an email about it. A server administrator who has lost the phone needs the same command.

### Email

The [worker](#what-needs-the-worker) sends the emails. If the mail server is down or refuses the settings, the worker tries again up to six times, the last time 31 to 38 hours after the first attempt. If the server refuses the recipient or the message with a `5xx` answer, there is no second attempt. A server administrator can list the emails that failed for good and send them again, see `/v1/server/jobs` in the [API](#api).

Everyone after the first user has to verify their email address, except a person who signs up with an invitation to that address. Until email is configured, password reset, a change of the email address, invitations to an organization and sign-up without an invitation (where [registration is open](docs/API_AUTHENTICATION.md#who-can-register)) answer `503`.

An administrator enters the SMTP settings at `/settings/smtp`: host, port, encryption, sign-in and sender address. The links in the emails start with `FIRMISTO_APP_URL`.

| Encryption | Usual port | What Firmisto does |
| --- | --- | --- |
| STARTTLS | 587 | Encrypts the connection with STARTTLS. If the server does not offer it, no email is sent. |
| TLS | 465 | Encrypts the connection from the start. |
| None | 25, 1025 | Sends without encryption, for a mail server on the same machine or network. A password is refused. |

With STARTTLS and TLS the server needs a certificate that the system trusts. **Automatic** sign-in uses PLAIN or LOGIN, whichever the server offers. **No sign-in** deletes the saved password.

The texts of the emails come with Firmisto in 7 languages. An organization can replace the invitation, the reminder, the notices about a completed, declined or expired document and their common frame at `/settings/emails`. See [docs/MULTILINGUAL.md](docs/MULTILINGUAL.md#emails).

**Send test email** uses the values in the form, saved or not. If it fails, the page shows the step that failed and the answer of the mail server.

An empty password field means the saved password, in a test and when you save. The saved password is only for the saved host and port. If you change one of them, enter the password again.

### Webhooks

A webhook gets the events that you choose: documents created, sent, completed, sealed, declined, expired and voided, and signers who opened, signed or declined. Firmisto signs each request as [Standard Webhooks](https://github.com/standard-webhooks/standard-webhooks) describes, tries ten times over about 75 hours, and keeps a log of deliveries for 30 days. Change webhooks and read the log at `/settings/webhooks`. [docs/WEBHOOKS.md](docs/WEBHOOKS.md) has the events, the retries, the API and receivers in Go, Node and Python.

A webhook cannot go to an address in the internal network unless [`FIRMISTO_ALLOWED_PRIVATE_NETS`](#configuration) has it. If it is set, the log keeps no answers of receivers, so that administrators of an organization cannot read what hosts of your internal network answer. A worker runs at most two slow jobs at a time for all organizations together: webhook deliveries, and no more than one of the two is a finished PDF. So receivers that do not answer delay the webhooks of others and the finished PDFs. Beside them a worker sends the rows of bulk sends one at a time, and builds one export at a time. More worker replicas help.

### Secrets in the database

`FIRMISTO_SECRET_KEY` encrypts these values with AES-256-GCM:

- the SMTP password, the Twilio token, the secret key of the storage and the MaxMind license key
- the client secret of the sign-in provider
- the secrets of the webhooks
- the two-factor secrets of the users
- the private keys that seal finished PDFs, and the password of the time service

Passwords of users, recovery codes, API keys, the refresh tokens of sessions, and the tokens in the links for signing, email verification, password reset, a change of the email address and invitations to an organization are stored only as hashes. Firmisto calculates the token of a signing link from `FIRMISTO_SECRET_KEY`, so whoever has this key and the database can make the links.

The rest is not encrypted: names, addresses, what signers filled in and the waiting webhooks in the database, and the [files](#files-and-backups) on the disk or in S3. Whoever has a backup can read them.

Firmisto has no command that changes the key. With a new key you go through the steps for a lost one below.

### Secrets that cannot be read

Firmisto cannot read a secret if the key is lost, or if the secret was stored before Firmisto encrypted them. The log names the table and the record.

If you have the old key, set it in `.env` and start the server and the worker again. If the key is lost, put a new one into `.env` and delete the record that Firmisto checks the key with:

```bash
docker compose exec -T postgres psql -U firmisto -d firmisto <<'SQL'
DELETE FROM setting WHERE key = 'secret_key_check';
SQL
docker compose up -d server worker
```

Codes from the apps of users with two-factor authentication stop working, and so do their recovery codes. Turn it off for them, one user at a time, with the [command for a lost phone](#lost-phone), and make sure first that the request comes from that person. If every administrator uses it, begin with one of them.

Signing links that were sent before still work with a new key. The next email to a signer, or `POST /v1/documents/:id/signers/:signer_id/link`, makes a new link, and the old one stops working.

PDFs that are already sealed stay valid, but three things can stop new ones. If the [time service](docs/API_AUTHENTICATION.md#time-service) has a password, no organization can seal until a server administrator enters it again with `PUT /v1/server/settings/tsa`. If the files are in S3, Firmisto can neither read nor store a PDF until the administrator enters the secret key of the storage again. An organization that has a signing key from before seals nothing until an owner or administrator [makes or loads a new one](docs/API_AUTHENTICATION.md#signing-keys). When all this is done, `POST /v1/documents/:id/seal` makes the PDFs that failed in the meantime.

After that an administrator enters the SMTP password, the Twilio token, the storage key, the MaxMind key and the client secret of the [sign-in provider](docs/OIDC.md) again under `/settings`. Until then sign-in through the provider fails, and an administrator signs in with a password. Each organization replaces the secrets of its [webhooks](#webhooks): delete the webhook and create it again, or send `PUT /v1/settings/webhooks/:id` with the secret. A new webhook does not get the events that waited. To send them, keep the old one, enter its secret and retry the dead `webhook.deliver` jobs with `POST /v1/server/jobs/:id/retry`.

### Services

Firmisto is one image, `ghcr.io/shurco/firmisto`, which `compose.yaml` starts in three ways. `FIRMISTO_VERSION` in `.env` chooses its tag.

| Service | Image | Purpose |
| --- | --- | --- |
| `server` | `ghcr.io/shurco/firmisto` | Web app and HTTP API |
| `worker` | `ghcr.io/shurco/firmisto` | Finished PDFs, emails, SMS, webhooks and background maintenance |
| `migrate` | `ghcr.io/shurco/firmisto` | Applies the database migrations and exits |
| `caddy` | `caddy:2-alpine` | Only with the `tls` profile: a certificate, ports 80 and 443 |
| `postgres` | `postgres:18-alpine` | Database |
| `redis` | `redis:7-alpine` | Counters of the request limits and short-lived secrets of the sign-in |

The containers of Firmisto run as the user `firmisto` (10001) on a read-only file system: they write to the volume at `/data` and to `/tmp`.

Migrations run on every start. To run them by hand:

```bash
docker compose run --rm migrate                  # apply
docker compose run --rm migrate migrate status   # list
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

When an organization seals its first document, Firmisto makes a key with a self-signed certificate. Adobe Acrobat then says that the identity of the signer is unknown and that the file has not been changed. To seal with a certificate of your own, load it as a PKCS#12 file. The web app has no page for keys or for the time service yet, see [Signing keys](docs/API_AUTHENTICATION.md#signing-keys).

### Files and backups

Uploaded PDFs, the pictures of their pages and the finished PDFs are in the folder `lc_files`, in `compose.yaml` inside the volume `firmisto_data`. A server administrator can send new files to S3 at `/settings/storage` instead.

The database refers to these files, so back up both together: `scripts/backup` writes both into one archive and `scripts/restore` puts it back, see [Backup and restore](docs/BACKUP.md). For files in S3 read [Files in S3](docs/BACKUP.md#files-in-s3).

Keep `FIRMISTO_SECRET_KEY` apart from the backups. It opens the private keys in the database. Without it the finished PDFs stay valid, but these keys [cannot seal anything new](#secrets-that-cannot-be-read).

### Limits for PDF files

Firmisto processes PDF files with PDFium in a WebAssembly sandbox that cannot read the disk of the server. One file may have:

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

Firmisto refuses a file that is encrypted or has restrictions, also when it opens without a password. It also refuses a file that is already signed, has an XFA form or hidden layers, has scripts, actions or attached files inside its pages, has a form value that the page does not show, or has damaged pictures, fonts or texts that programs show in different ways. Links in a file stop working after the upload, and letters in a font that is not in the file can be missing from the pages. The editor warns about both. The server and the worker process one file at a time each, and another upload waits for its turn. Each of them needs up to 512 MB for that file on top of its own memory, so give each container 1 GB. The images and `compose.yaml` set `GOMEMLIMIT=350MiB`, which keeps that other memory small.

Up to four uploads to templates wait, each for at most 2 minutes. The server answers `503` to a fifth one, and to one whose wait is over. The page that checks signatures shares that turn with the uploads: four of its files can be there at once, one of each client, and the server answers `429` to the next one. A finished PDF has at most 50 MB and 600 pages, with the page of signatures. Large pictures that signers put into many places can pass these limits. Firmisto finds that out only after everybody has signed: the document gets no PDF, and its journal has `document.seal_failed` with the reason `too_large`.

The limits are in the code and have no setting.

## Upgrading

[docs/UPGRADE.md](docs/UPGRADE.md) has the steps: stop Firmisto, make a backup, get the new version, apply the migrations, start. The server refuses a database whose migrations are not those of its version and says what to run. [CHANGELOG.md](CHANGELOG.md) lists what changed.

## Development

You need:

- Go 1.27
- [Bun](https://bun.sh) 1.3
- Docker, for PostgreSQL 18 and Redis 7
- [goose](https://github.com/pressly/goose), for migrations. `./scripts/tools` installs it.
- poppler, only for the tests: `pdftotext`, `pdfimages` and `pdfsig` read the PDFs that Firmisto writes. Without it these tests are skipped. Install `poppler-utils` with apt or apk, or `poppler` with Homebrew.

### Backend

```bash
cp .env.dev.example .env        # set FIRMISTO_SECRET_KEY in it
docker compose -f compose.dev.yaml up -d postgres redis
./scripts/migration up

set -a; . ./.env; set +a        # the binaries do not read .env themselves
go build -o bin/firmisto ./cmd/server
./bin/firmisto                    # http://localhost:8088
```

The server keeps uploaded and finished files next to its binary, so here they are in `bin/`. With `go run`, that is a temporary folder: set `FIRMISTO_DATA_DIR` to an absolute path if you prefer `go run`.

Start `./bin/firmisto worker` with the same environment, if you work on something that [needs it](#what-needs-the-worker).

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
| `admin@firmisto.local` | `admin123` | Administrator |
| `user1@firmisto.local` | `user123` | User |
| `user2@firmisto.local` | `user234` | User |
| `company@firmisto.local` | none, cannot sign in | Administrator |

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
| `FIRMISTO_JWT_SECRET` | none, required | Secret for signing JWT |
| `FIRMISTO_SECRET_KEY` | none, required | Key that encrypts the secrets in the database, 32 bytes in base64. Make one with `openssl rand -base64 32`. The server and the worker need the same key and do not start with another one |
| `FIRMISTO_HTTP_ADDR` | `0.0.0.0:8088` | Address where the server listens, for the web app and the API |
| `FIRMISTO_APP_URL` | none, required | Public address of the web app and the API with `http://` or `https://`. Signing links, the links in emails and the QR code of finished PDFs start with it. |
| `FIRMISTO_SOURCE_URL` | `https://github.com/shurco/firmisto` | Where the source code of this build is, with `http://` or `https://`. It is the "Source code" link of the web app and of the signing page. If you change Firmisto and let others use it over a network, put the address of your source here: the license asks for it. |
| `FIRMISTO_TRUST_LIST_DOWNLOAD` | `true` | The worker downloads the Adobe trust lists once a day. `false` stops that. Lists that are already there stay in use; without any, the PDF check does not look the issuer up and says so. |
| `FIRMISTO_REVOCATION_CHECK` | `true` | The PDF check asks the issuers of the certificates in a file whether they are revoked. `false` stops that. The check then answers `unconfirmed` for a trusted certificate, unless the file carries a signed answer of the issuer. |
| `FIRMISTO_CORS_ALLOWED_ORIGINS` | empty | Allowed origins, separated by commas. Empty allows any origin, but without credentials. |
| `FIRMISTO_TRUSTED_PROXIES` | empty | Addresses and subnets of proxies, separated by commas. Firmisto takes the address of a visitor from `X-Forwarded-For` only if the request comes from one of them. Empty trusts nobody. A wrong value stops the start. `compose.yaml` adds its own Caddy, see [A proxy in front of Firmisto](#a-proxy-in-front-of-firmisto) |
| `FIRMISTO_ALLOWED_PRIVATE_NETS` | empty | Internal addresses and subnets where webhooks may go, separated by commas, for example `10.0.5.0/24`. By default a webhook cannot go to a private or local address, so it does not reach the server itself or its network. Everyone who manages webhooks can reach what you add. The metadata services of clouds stay closed. The server and the worker need the same value, and a wrong one stops the start |
| `FIRMISTO_DEV_MODE` | `false` | For local work. If no origins are set, allow the usual localhost ports. `FIRMISTO_APP_URL` is then `http://localhost:5173` by default |
| `FIRMISTO_POSTGRES_URL` | `postgres://firmisto:postgresPassword@localhost:5432/firmisto?pool_max_conns=10` | PostgreSQL connection |
| `FIRMISTO_REDIS_ADDRESS` | `localhost:6379` | Redis address |
| `FIRMISTO_REDIS_PASSWORD` | `redisPassword` | Redis password |
| `FIRMISTO_WORKER_GRPC_ADDR` | `127.0.0.1:8089` | The worker listens here and the server connects to it. Do not expose it to the internet. |
| `FIRMISTO_WORKER_GRPC_TOKEN` | value of `FIRMISTO_JWT_SECRET` | Token for calls from the server to the worker |
| `FIRMISTO_DATA_DIR` | folder of the binary, `/data` in the image | Where `lc_files` and the GeoLite2 database are |

`compose.yaml` sets most of these itself. In `.env` it reads `FIRMISTO_APP_URL`, `FIRMISTO_JWT_SECRET`, `FIRMISTO_SECRET_KEY`, `POSTGRES_PASSWORD` and `REDIS_PASSWORD`, which must be set, and `FIRMISTO_WORKER_GRPC_TOKEN`, `FIRMISTO_TRUSTED_PROXIES`, `FIRMISTO_ALLOWED_PRIVATE_NETS`, `FIRMISTO_SOURCE_URL`, `FIRMISTO_TRUST_LIST_DOWNLOAD`, `FIRMISTO_REVOCATION_CHECK`, `POSTGRES_USER`, `POSTGRES_DB` and `TZ`. It also reads three settings of its own: `FIRMISTO_VERSION` (required, the tag of the image), `FIRMISTO_LISTEN` (`127.0.0.1:8088` by default) and `COMPOSE_PROFILES=tls`.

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

Firmisto is one program, `firmisto`.

- `firmisto server` is the HTTP API (Fiber v3) with the web app. By default it keeps files on its own disk. Run one instance.
- `firmisto worker` [makes the finished PDFs and sends the emails, SMS and webhooks](#what-needs-the-worker) from a queue in PostgreSQL. It also updates the Adobe trust lists once a day and the GeoLite2 database twice a week, and looks up signer locations for the server over gRPC. It downloads GeoLite2 from MaxMind, only after an administrator has entered their own MaxMind license key under `/settings/geolocation`. Without one, Firmisto works but does not show where signers are.
- `web/private` is the web app (Svelte 5, SvelteKit 2, Vite), built to static files.
- PostgreSQL holds the data and the sessions, Redis the counters of the request limits and short-lived secrets such as the one of a 2FA setup. While Redis is down, the limits do not work.

The server and the worker do not run migrations: `firmisto migrate` does. They stop with an error if the database schema is missing.

```
cmd/server               entry point of firmisto: server, worker, migrate, operator commands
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
docker/                  Dockerfile and Caddy configuration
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
- [ ] White label: own domain, CSS and fonts, and no line "Signed via Firmisto"
- [ ] 14 languages on the signing page, right-to-left text
- [ ] Calculated fields
- [ ] File storage in Google Cloud Storage and Azure
- [ ] Analytics dashboard
- [ ] External certificate authorities
- [ ] Mobile app
- [ ] eIDAS

## Contributing

Bug reports, ideas and code are welcome. [CONTRIBUTING.md](CONTRIBUTING.md) says how; code needs a signed [contributor license agreement](CLA.md). Report security problems privately, as [SECURITY.md](.github/SECURITY.md) says. The name "Firmisto" has its own [rules](TRADEMARK.md).

## License

[GNU Affero General Public License v3.0](LICENSE), only this version (`AGPL-3.0-only`). Versions that were given out under the GNU General Public License v3.0 stay under it. If you change Firmisto and let others use it over a network, section 13 of the license asks you to offer them your source code; `FIRMISTO_SOURCE_URL` sets the link. Third-party material and its licenses are listed in [THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md).
