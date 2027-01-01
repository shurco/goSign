# Change log

What changes for the people who run Firmisto and for programs that use its API. How to upgrade: [docs/UPGRADE.md](docs/UPGRADE.md).

Data is kept between releases starting with `v1.0.0-rc.1`. No version has been released yet.

## Unreleased (1.0.0-rc.1)

Compared with the builds that had an `nginx` service and three images. Nothing carries over from them.

### Changed

- goSign is now Firmisto, and no old name works any more: the image, the command, the `FIRMISTO_` variables, the database and its user, the cookies and the prefix of API keys (`fm_live_`). The lines below keep the names of the time when they were written.
- One image, `ghcr.io/shurco/gosign`, with the commands `server`, `worker`, `migrate`, `make-admin`, `reset-2fa`, `unlink-oidc` and `version`. The server has the web app and answers on `127.0.0.1:8088`.
- `.env` needs `GOSIGN_VERSION` and `GOSIGN_APP_URL`, and the passwords of PostgreSQL and Redis have no defaults. `APP_DOMAIN`, `PUBLIC_SCHEME` and `API_DOMAIN` are gone.
- The files of both the server and the worker are in the volume `gosign_data`.
- The server and the worker start only when the database has exactly the migrations of their version, and their log names the command to run. `migrate` refuses a database of a newer version.
- The first administrator of a new server needs the setup link from the server log. After that, people join by invitation unless a server administrator opens the registration.
- Sessions are records in the database, and everybody signs in again after the upgrade.
- One OpenID Connect provider takes the place of the sign-in with Google and GitHub.

### Added

- [docs/INSTALL.md](docs/INSTALL.md): from a clean machine to a signed PDF, with TLS through Caddy if you want it.
- `scripts/backup` and `scripts/restore`, see [docs/BACKUP.md](docs/BACKUP.md).
- Fields from PDF forms and from [tags in the text](docs/TEXT_TAGS.md) of a document.
- Status of the server for its administrator: database, Redis, storage, worker, email, signing key, address and clock.

### Removed

- The `nginx` service, the separate migration image and MinIO.
- The tables `legacy_account`, `legacy_user_account` and `legacy_template_folder`, which an earlier migration kept for its way back.
- Custom domains and custom CSS.
