# Backup and restore

Two scripts in the folder of Firmisto do both. They work with the Docker Compose installation of [INSTALL.md](INSTALL.md) and read `.env`. The machine needs `tar` and `sha256sum`.

## What a backup holds

One `.tar` file with the version of Firmisto, a dump of the database (`pg_dump -Fc`), the files from `lc_files` and a checksum of each.

It does not hold:

- `.env`, and with it `FIRMISTO_SECRET_KEY`. Keep a copy of the key somewhere else. The database keeps the signing keys of organizations, the SMTP password and the two-factor secrets encrypted with it. Without the key they are lost. PDFs that are already signed stay valid.
- files in an S3 bucket, see [Files in S3](#files-in-s3).
- Redis (request limits and short-lived sign-in data), the GeoLite2 database and the certificates of Caddy. Firmisto and Caddy get or make them again.

The archive is not encrypted. Anyone who has it can read your documents, so keep it where only you can.

Restore only archives that you made and kept yourself. An archive is loaded with full rights over the database, and the checksums inside it find damage, not a change that somebody made on purpose.

## Make a backup

```sh
scripts/backup                     # into ../firmisto-backups
scripts/backup /mnt/backups/firmisto # into a folder of your choice
```

Firmisto keeps running. The database is dumped first and the files are packed after it. A stored file never changes, so the two fit together. A logo or an export that is deleted between the two steps is missing from the archive.

While it works the script needs room for two copies of the archive in that folder. It deletes no old backups. Copy the archives to another machine, and back up before you change `FIRMISTO_VERSION`.

A nightly run from cron, as a user who may run Docker:

```sh
30 2 * * * /opt/firmisto/scripts/backup /mnt/backups/firmisto
```

## Restore

A backup goes back into the same version of Firmisto. To move to a newer version, restore first and then [upgrade](UPGRADE.md).

### On a new machine

1. Get the code of the version that made the backup, as in [INSTALL.md](INSTALL.md).
2. Put your copy of `.env` into the folder. If you have only the key, make a new `.env` as INSTALL.md shows and put the old `FIRMISTO_SECRET_KEY` into it. `FIRMISTO_VERSION` must be the one of the backup.
3. Get the image: `GIT_COMMIT=$(git rev-parse --short HEAD) docker compose build`.
4. Restore:

   ```sh
   scripts/restore /path/to/firmisto-20270101T023000Z.tar
   ```

The script checks the archive and the version, loads the database and the files and starts Firmisto. It unpacks the archive next to it, so that folder needs free space and must be writable. If the script fails after it has stopped the server and the worker, the database you had is still there: start them with `docker compose up -d`.

### Over an installation with data

A database with users is left alone unless you say so:

```sh
scripts/restore --force /path/to/firmisto-20270101T023000Z.tar
```

The server and the worker stop for the restore. The present database is renamed to `firmisto_before_<time>` and stays until you drop it; the script prints the command. Files that are there stay too, and the files of the backup are added to them.

### Another FIRMISTO_SECRET_KEY

With a key that is not the one of the backup the server does not start, and the script shows its log:

```text
FIRMISTO_SECRET_KEY is not the key that this database was first started with.
```

Put the right key into `.env` and run `docker compose up -d`. The data is already in place. If the key is lost, see [Secrets that cannot be read](../README.md#secrets-that-cannot-be-read).

## Files in S3

With S3 storage the database is still in the archive, but the files stay in the bucket and the script does not copy them. Turn on versioning, so that a deleted or overwritten object can be brought back:

```sh
aws s3api put-bucket-versioning --bucket your-bucket --versioning-configuration Status=Enabled
```

Other S3-compatible storages have the same setting under their own tools. Keep old versions at least as long as you keep database backups: a lifecycle rule that expires noncurrent versions sets that time. Versions live in the same account as the bucket, so to survive the loss of the account, replicate the bucket to another one.

After a restore Firmisto reads the files from the bucket that the database names. If an object was deleted since the backup, bring back its earlier version.
