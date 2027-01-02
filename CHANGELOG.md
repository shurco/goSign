# Change log

What changes for the people who run Firmisto and for programs that use its API. How to upgrade: [docs/UPGRADE.md](docs/UPGRADE.md).

Data is kept between releases starting with `v1.0.0-rc.1`. No version has been released yet.

## Unreleased (1.0.0-rc.1)

Compared with the builds that had an `nginx` service and three images. Nothing carries over from them.

### Changed

- The license is now the GNU Affero General Public License, version 3 only (`AGPL-3.0-only`). Versions that were already given out under GPLv3 stay under GPLv3. Under the new license, whoever changes Firmisto and lets others use it over a network offers them the source code. Every page has a "Source code" link with the version; `FIRMISTO_SOURCE_URL` sets its address.
- goSign is now Firmisto, and no old name works any more: the image, the command, the `FIRMISTO_` variables, the database and its user, the cookies and the prefix of API keys (`fm_live_`).
- One image, `ghcr.io/shurco/firmisto`, with the commands `server`, `worker`, `migrate`, `make-admin`, `reset-2fa`, `unlink-oidc` and `version`. The server has the web app and answers on `127.0.0.1:8088`.
- `.env` needs `FIRMISTO_VERSION` and `FIRMISTO_APP_URL`, and the passwords of PostgreSQL and Redis have no defaults. `APP_DOMAIN`, `PUBLIC_SCHEME` and `API_DOMAIN` are gone.
- The files of both the server and the worker are in the volume `firmisto_data`.
- The server and the worker start only when the database has exactly the migrations of their version, and their log names the command to run. `migrate` refuses a database of a newer version.
- The first administrator of a new server needs the setup link from the server log. After that, people join by invitation unless a server administrator opens the registration.
- Sessions are records in the database, and everybody signs in again after the upgrade.
- One OpenID Connect provider takes the place of the sign-in with Google and GitHub.

### Added

- [docs/INSTALL.md](docs/INSTALL.md): from a clean machine to a signed PDF, with TLS through Caddy if you want it.
- `scripts/backup` and `scripts/restore`, see [docs/BACKUP.md](docs/BACKUP.md).
- Fields from PDF forms and from [tags in the text](docs/TEXT_TAGS.md) of a document.
- Status of the server for its administrator: database, Redis, storage, worker, email, signing key, address and clock.
- `FIRMISTO_TRUST_LIST_DOWNLOAD=false` and `FIRMISTO_REVOCATION_CHECK=false` turn off the download of the Adobe trust lists and the questions about revoked certificates. The PDF check says what it did not check.
- [The list of features that stay free](docs/FREE_FEATURES.md) and [what a server sends to other hosts](docs/PRIVACY.md).
- The license texts of the Go modules and npm packages in the images and the release archives, and [docs/PROVENANCE.md](docs/PROVENANCE.md).

### Removed

- The `nginx` service, the separate migration image and MinIO.
- The old database migrations, replaced by one baseline: a database of an earlier build cannot be upgraded. Also removed: `POST /v1/templates/:id/conditions/validate`, the `tags` filter and `slug` of templates, and the `settings` and `description` fields of `POST /v1/templates/from-file`.
- Custom domains and custom CSS.
- The download of the GeoLite2 database from an address of your own. The worker downloads it from MaxMind with your license key; without internet access, put `GeoLite2-City.mmdb` into the data folder yourself.
