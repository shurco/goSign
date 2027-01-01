# Upgrading Firmisto

Between releases, starting with `v1.0.0-rc.1`, an upgrade keeps your data. Before you start, read the [change log](../CHANGELOG.md) for the versions between yours and the new one.

No release has been published yet.

## Upgrade a release

Run the commands in the folder of Firmisto, in this order. Stop the server and the worker before the backup, so that nothing is signed between the backup and the upgrade.

```sh
docker compose stop server worker
scripts/backup                  # see BACKUP.md; note the name of the archive
git fetch --tags
git checkout v1.0.0-rc.2        # the version you want; without a release: git pull
```

In `.env` set `FIRMISTO_VERSION` to the new version. It is the tag of the image, so a new name keeps the old image for the way back. Then get the image, apply the migrations and start:

```sh
GIT_COMMIT=$(git rev-parse --short HEAD) docker compose build  # there are no published images yet
docker compose run --rm migrate
docker compose up -d --wait --remove-orphans
docker compose exec server firmisto version
```

If a step fails or is interrupted, solve the cause and run that step again. Each migration is one transaction: it is applied as a whole or not at all. The server and the worker do not start until the database has exactly the migrations of their version, and their log names the command.

A new major version of PostgreSQL does not open the files of the old one. When an upgrade brings one, dump the database with the old version, start the new one on an empty volume and restore the dump.

### Back to the release before

An old version does not start with the database of a newer one. Go back with the backup that you made before the upgrade. Everything that happened after it is lost.

```sh
docker compose stop server worker
git checkout v1.0.0-rc.1        # the version of the backup
# in .env set FIRMISTO_VERSION back
scripts/restore --force ../firmisto-backups/firmisto-<time>.tar
```

The database of the newer version stays under another name until you drop it, see [Restore](BACKUP.md#restore).
