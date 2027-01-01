# Installing goSign

These steps take a machine with nothing of goSign on it to a signed PDF. Docker Compose runs the server, the worker, PostgreSQL and Redis.

You need Linux on amd64 or arm64 with [Docker Engine](https://docs.docker.com/engine/install/) and the Compose plugin, `git`, `curl` and `openssl`. The server and the worker can each take up to 1 GB of memory.

CI runs every `bash` block of this page, in order, on a clean machine.

## 1. Get goSign

```sh
git clone https://github.com/shurco/gosign.git
cd gosign
```

## 2. Make the settings

`scripts/setup` writes `.env` with the address of goSign and new random secrets. If the file is there already, the script leaves it alone and fails.

```bash
./scripts/setup http://localhost:8088
```

Give the address that people will open. Run `./scripts/setup` without it, and the script asks.

Keep a copy of `GOSIGN_SECRET_KEY` somewhere safe, apart from the database backups. It encrypts the secrets in the database, and nobody can read them without it.

[.env.example](../.env.example) lists the other settings.

## 3. Build and start

No release has been published yet, so build the image on the machine. `GOSIGN_VERSION` is the tag that the image gets, and `GIT_COMMIT` lets `gosign version` say which code it was built from.

```bash
GIT_COMMIT=$(git rev-parse --short HEAD) docker compose build
docker compose up -d --wait
curl -sS --fail http://localhost:8088/health
```

The database is filled before the server starts: the `migrate` service applies the migrations that are built into the image, and exits.

goSign takes port 8088. For another one, give that address to `scripts/setup` and add `GOSIGN_LISTEN` to `.env`, for example `GOSIGN_LISTEN=127.0.0.1:9000` for `http://localhost:9000`.

## 4. Sign a document

While goSign has no users, the server writes a setup link into its log:

```bash
docker compose logs server | grep -o 'http[^" ]*/setup#token=[0-9a-f]*' | tail -n 1
```

Open the link and create the first user, who administers the server and needs no email. Nobody can do that without the link. After the first user, registration is closed and other people join by invitation. The web app then shows what to set up next.

Then upload a PDF, place a signature field on it, add a signer and send the document. goSign shows the signing link of the signer. Open it, sign, and download the finished PDF.

The same with `curl`: [From a PDF to a signed document](API.md#from-a-pdf-to-a-signed-document).

Emails go out once an administrator has entered an SMTP server, see [Email](../README.md#email).

## Open it to other computers

As installed, goSign listens on the machine itself only. Choose one way to put it on a network.

### With the built-in proxy

Caddy comes with the stack and gets a certificate from Let's Encrypt. The name must point to your machine, and ports 80 and 443 must be reachable from the internet. Set in `.env`, with your own name:

```sh
GOSIGN_APP_URL=https://sign.example.com
COMPOSE_PROFILES=tls
```

Then run `docker compose up -d --wait`.

### With your own proxy

Point the proxy at `127.0.0.1:8088`, set `GOSIGN_APP_URL` to the public address and read [A proxy in front of goSign](../README.md#a-proxy-in-front-of-gosign). A proxy on another machine also needs `GOSIGN_LISTEN` with an address of this one, for example `GOSIGN_LISTEN=192.0.2.10:8088`.

## Commands

Run them in the folder of goSign.

| Command | What it does |
| --- | --- |
| `docker compose exec server gosign version` | The version that runs |
| `docker compose exec server gosign make-admin <email>` | Make a user an administrator of the server |
| `docker compose exec server gosign reset-2fa <email>` | Turn two-factor authentication off for a user, see [Lost phone](../README.md#lost-phone) |
| `docker compose exec server gosign unlink-oidc <email>` | Remove the link to the [sign-in provider](OIDC.md#removing-a-link) |
| `docker compose run --rm migrate migrate status` | The migrations and whether each is applied |
| `docker compose logs -f server worker` | The logs |
| `docker compose up -d --scale worker=3` | More workers |
| `docker compose stop`, `docker compose start` | Stop goSign and start it again |

To back up goSign and to restore it, see [BACKUP.md](BACKUP.md). To update it, see [UPGRADE.md](UPGRADE.md).
