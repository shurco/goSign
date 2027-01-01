# API

This page takes you from an empty server to a signed PDF with `curl`, and then goes through the rest of the API. CI runs every `bash` block on this page, in order, against a new server.

You need a running Firmisto with its worker (see [Quick start](../README.md#quick-start-with-docker)), `bash`, `curl`, [`jq`](https://jqlang.org) and a PDF. Run the blocks in one shell, because later ones use the variables of earlier ones.

- [Rules of every request](#rules-of-every-request)
- [From a PDF to a signed document](#from-a-pdf-to-a-signed-document)
- [Documents](#documents)
- [Templates](#templates)
- [Bulk sending from CSV](#bulk-sending-from-csv)
- [Export of the archive](#export-of-the-archive)
- [Brand of an organization](#brand-of-an-organization)
- [Errors](#errors)

[Webhooks](WEBHOOKS.md), [embedded signing](EMBEDDED_SIGNING.md) and [authentication with rate limits](API_AUTHENTICATION.md) have pages of their own. The machine-readable description of the public routes is at `/v1/openapi.json`.

## Rules of every request

The web app and the API share one address. All API routes start with `/v1`.

An answer is JSON with `success`, `message` and `data`. An error has a `code` as well. Tell errors apart by `code`, because messages can change:

```json
{"success": false, "message": "fields go with files: a template and a form have their own", "code": "validation_failed"}
```

A list answers with `data.items` and `data.next_cursor`. `limit` is at most 100. Send `next_cursor` back as `cursor` for the next part; it is empty at the end.

A request from a program carries an API key in `X-API-Key`. A person signed in to the web app uses `Authorization: Bearer <access token>`.

`POST /v1/documents`, `/v1/templates`, `/v1/batches` and `/v1/exports` accept the header `Idempotency-Key`, up to 255 printable ASCII characters. For 24 hours, the same key with the same body from the same sender returns the first answer with `Idempotency-Replayed: true` and creates nothing. Use it whenever you retry after a timeout.

## From a PDF to a signed document

### 1. Get an API key

Set the address of your server and a PDF of yours. The default address below is the one of the [Quick start](../README.md#quick-start-with-docker) and of the [development setup](../README.md#development).

```bash
FIRMISTO=${FIRMISTO:-http://localhost:8088}
PDF=${PDF:-contract.pdf}
EMAIL=${EMAIL:-admin@example.com}
PASSWORD=${PASSWORD:-change-this-password}
```

A server without users writes a link `…/setup#token=…` into its log. The token creates the first user, who administers the server and needs no email. With Docker Compose, run this block in the folder of Firmisto: it reads the token from the log. Elsewhere, put the end of the link into a variable first, with `export SETUP_TOKEN=…`. If your server has users already, skip this block.

```bash
SETUP_TOKEN=${SETUP_TOKEN:-$(docker compose logs server | grep -o 'setup#token=[0-9a-f]*' | tail -n 1 | cut -d = -f 2)}

curl -sS --fail-with-body "$FIRMISTO/v1/auth/setup" \
  -H "Content-Type: application/json" \
  -d "{\"token\":\"$SETUP_TOKEN\",\"email\":\"$EMAIL\",\"password\":\"$PASSWORD\",\"first_name\":\"Ada\",\"last_name\":\"Admin\"}"
```

Sign in and make a key. The key of this page has the role `admin`, because it also manages webhooks and exports. For documents alone, `member` is enough. The key is shown once.

```bash
ACCESS_TOKEN=$(curl -sS --fail-with-body "$FIRMISTO/v1/auth/signin" \
  -H "Content-Type: application/json" \
  -d "{\"email\":\"$EMAIL\",\"password\":\"$PASSWORD\"}" | jq -r .data.access_token)

API_KEY=$(curl -sS --fail-with-body "$FIRMISTO/v1/settings/api" \
  -H "Authorization: Bearer $ACCESS_TOKEN" \
  -H "Content-Type: application/json" \
  -d '{"name":"API example","role":"admin"}' | jq -r .data.key)
```

You can also make a key in the web app, under Settings, API keys.

### 2. Create and send a document

One request uploads the PDF, places the fields, names the signer and sends the document:

```bash
DOCUMENT=$(curl -sS --fail-with-body "$FIRMISTO/v1/documents" \
  -H "X-API-Key: $API_KEY" \
  -H "Idempotency-Key: order-1001" \
  -F "file=@$PDF" \
  -F 'data={
    "name": "Service agreement",
    "send": true,
    "external_id": "order-1001",
    "metadata": {"customer": "42"},
    "signers": [{"role": "client", "name": "Ann Lee", "email": "ann@example.com", "delivery": "link"}],
    "fields": [
      {"type": "signature", "name": "Signature", "signer": "client", "page": 1, "x": 0.1, "y": 0.8, "w": 0.3, "h": 0.06, "required": true}
    ]
  }')
DOCUMENT_ID=$(echo "$DOCUMENT" | jq -r .data.id)
SIGNING_URL=$(echo "$DOCUMENT" | jq -r '.data.signers[0].signing_url')
echo "$SIGNING_URL"
```

What goes into `data`:

| Key | Meaning |
| --- | --- |
| `name` or `title` | Required with files |
| `signers[]` | `role` (your own word for this signer), `name`, `email`, `delivery`, and `order`: 1, 2, 3 for one after another, 1, 1, 1 for all at once. Without `order` they sign in the order of the list |
| `signers[].delivery` | `email`: Firmisto emails the link, so the server needs [email](../README.md#email). `link`: no email, the answer has `signing_url` and you pass it on |
| `fields[]` | `type` (`signature`, `initials`, `text`, `number`, `date`, `checkbox`, `phone`, `image`, `file`, `stamp`), `name`, `signer` (a role), `page`, `x`, `y`, `w`, `h`, `required` |
| `values` | Answers to fill in ahead, by the id, the name or the `external_name` of a field. A field of `fields[]` has the id `fields[0]`, `fields[1]` and so on. Not for signatures, images and files |
| `send` | `false` (the default) keeps a draft |
| `expires_at` | Deadline in RFC 3339. Left out: the default of the organization, 30 days unless somebody has changed it. `null`: none |
| `reminder_days` | Days after the invitation for a reminder, `[]` for none |
| `external_id`, `metadata` | Yours: up to 255 characters and 16 KB. Webhooks carry them back |

`page` counts from 1 across all files. `x`, `y`, `w` and `h` are parts of the page from 0 to 1, from its top left corner. A wrong field is named in the answer, for example `fields[0].page`.

Instead of multipart you can send JSON with `"files": [{"content_base64": "..."}]` and the same keys. A request can have up to 10 files and at most 51 MB in all. Firmisto does not fetch a file from an address.

If a file has a PDF form, its empty fields become fields of the document, next to `fields[]`, and go to the first signer. The tooltip of a field is its name, and `external_name` keeps the name it has in the form, so `values` can use that one. A field that already has a text, a choice or a ticked box stays part of the page, so the signer cannot change it and `values` has no field for it. Read-only fields, buttons and a text that a field shows without holding a value stay part of the page too. A field with such a text, or a drop-down whose value is none of its choices, adds the warning `fields_not_imported`.

A value that stays part of the page has to be drawn by the file, and files of LibreOffice do not draw their values. Firmisto refuses such a file with `pdf_value_without_appearance`. Send it with the fields empty, or make a template from it. A file whose form would take the document past 500 fields, or past 10,000 places or choices, keeps the form on its pages, and the answer has the same warning.

A template made from a file keeps the filled fields: the value becomes the default of its field, also if the file does not draw it. A value that is none of the choices of its drop-down or list stays part of the page, and the limits on fields, places and choices are the same. For documents and templates alike, a file is refused with `pdf_value_without_appearance` if two widgets of one field hold different values and the second one is not drawn.

Tags such as `{{signature signer=tenant}}` in the text of a file become fields too, at the place of the tag. `signer` is the `role_id` of a signer of the request or their number in the list. A tag that cannot become a field refuses the request with 422 `tags_invalid`, and `data.problems` lists what is wrong. The syntax is in [TEXT_TAGS.md](TEXT_TAGS.md).

`"import": {"form": false, "tags": false}` leaves the forms and the tags as they are on the pages. Both are on by default. The answer counts the fields under `import.form_fields` and `import.tag_fields`.

Firmisto refuses a PDF that is encrypted, signed already or damaged, among others: the code starts with `pdf_`, see [limits for PDF files](../README.md#limits-for-pdf-files).

### 3. The signer signs

Send `signing_url` to the signer. They open it, fill in the fields and sign. A [webhook](WEBHOOKS.md) tells you when they have, or you can ask for the document.

A test of your integration can sign without a browser, with the routes that the signing page itself uses. Do this only for test documents: the journal records the signature as the signer's.

```bash
SIGN_TOKEN=${SIGNING_URL##*/}
VIEW=$(curl -sS --fail-with-body "$FIRMISTO/v1/sign/$SIGN_TOKEN")
PNG="data:image/png;base64,iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mNk+M9QDwADhgGAWjR9awAAAABJRU5ErkJggg=="

curl -sS --fail-with-body -X POST "$FIRMISTO/v1/sign/$SIGN_TOKEN/open"

jq -n --arg png "$PNG" --argjson view "$VIEW" \
  '{values: {"fields[0]": $png}, consent: {version: $view.data.consent.version, locale: $view.data.consent.locale}}' |
  curl -sS --fail-with-body "$FIRMISTO/v1/sign/$SIGN_TOKEN/complete" \
    -H "Content-Type: application/json" --data-binary @-
```

### 4. Download the signed PDF

After the last signature the worker makes the PDF. `sealed` turns `true` when it is there, usually within seconds. The webhook `document.sealed` says the same.

```bash
for attempt in $(seq 60); do
  SEALED=$(curl -sS --fail-with-body "$FIRMISTO/v1/documents/$DOCUMENT_ID" -H "X-API-Key: $API_KEY" | jq -r .data.sealed)
  if [ "$SEALED" = true ]; then break; fi
  sleep 2
done

curl -sS --fail-with-body -o signed.pdf "$FIRMISTO/v1/documents/$DOCUMENT_ID/file" -H "X-API-Key: $API_KEY"
```

Until then `file` answers `409` `file_not_ready`. If the worker gives up, the code is `seal_failed`, the [journal](API_AUTHENTICATION.md#the-finished-pdf) says why, and `POST /v1/documents/:id/seal` tries again.

The PDF is sealed with the key of your organization. Check it with `pdfsig signed.pdf`, on the `/verify` page of your server, or with `POST /v1/verify/pdf`, which takes the file in the multipart field `document` and needs no sign-in.

The key that Firmisto makes has a [self-signed certificate](API_AUTHENTICATION.md#signing-keys), so a checker that was not given it does not trust it. This is expected and does not mean that signing failed. `pdfsig` reports an unknown issue with the certificate. `/v1/verify/pdf` answers with the status `untrusted`, and `issued_here` of the signature is `true`.

## Documents

A document is `draft`, `sent`, `completed`, `declined`, `expired` or `voided`. A signer is `waiting`, `invited`, `opened`, `signed` or `declined`.

Find documents. The filters narrow each other:

| Parameter | Keeps |
| --- | --- |
| `status` | One state |
| `external_id` | Documents with exactly this `external_id` |
| `template_id` | Documents made from a template |
| `created_after` | Documents made after a time, as `2027-01-31T15:04:05Z` |
| `q` | Part of the title, or of the name or email of a signer |
| `group` | `mine` (your turn), `others`, `draft`, `archive` |

```bash
curl -sS --fail-with-body "$FIRMISTO/v1/documents?status=completed&external_id=order-1001&created_after=2027-01-01T00:00:00Z&limit=20" \
  -H "X-API-Key: $API_KEY"
```

`data.counts` in the answer counts all documents of the organization by `group` and ignores the filters.

Read the signers and the journal of a document:

```bash
curl -sS --fail-with-body "$FIRMISTO/v1/documents/$DOCUMENT_ID/signers" -H "X-API-Key: $API_KEY"
curl -sS --fail-with-body "$FIRMISTO/v1/documents/$DOCUMENT_ID/events" -H "X-API-Key: $API_KEY"
```

`events` also tells in `data.chain` whether the journal still fits the document, see [the journal](API_AUTHENTICATION.md#journal-of-a-document).

### Change a sent document

A sent document takes a new `expires_at` (in the future, or `null`), `reminder_days`, `external_id` and `metadata`. Signatures stay. `metadata` replaces the old object.

```bash
SECOND=$(curl -sS --fail-with-body "$FIRMISTO/v1/documents" \
  -H "X-API-Key: $API_KEY" \
  -F "file=@$PDF" \
  -F 'data={"name": "Second agreement", "send": true, "signers": [{"role": "client", "name": "Bob", "email": "bob@example.com", "delivery": "link"}], "fields": [{"type": "signature", "signer": "client", "page": 1, "x": 0.1, "y": 0.8, "w": 0.3, "h": 0.06}]}')
SECOND_ID=$(echo "$SECOND" | jq -r .data.id)
SIGNER_ID=$(echo "$SECOND" | jq -r '.data.signers[0].id')

curl -sS --fail-with-body -X PATCH "$FIRMISTO/v1/documents/$SECOND_ID" \
  -H "X-API-Key: $API_KEY" -H "Content-Type: application/json" \
  -d '{"expires_at": "2099-01-31T00:00:00Z", "reminder_days": [2], "external_id": "order-1002"}'
```

### Correct a signer, get a link

You can change the name and email of a signer until they have signed. The old link then stops working, so ask for the new one. The journal records who asked for a link.

```bash
curl -sS --fail-with-body -X PATCH "$FIRMISTO/v1/documents/$SECOND_ID/signers/$SIGNER_ID" \
  -H "X-API-Key: $API_KEY" -H "Content-Type: application/json" \
  -d '{"name": "Bob Stone", "email": "bob.stone@example.com"}'

curl -sS --fail-with-body -X POST "$FIRMISTO/v1/documents/$SECOND_ID/signers/$SIGNER_ID/link" -H "X-API-Key: $API_KEY"
```

### Withdraw a document

A sent document needs a `reason`.

```bash
curl -sS --fail-with-body "$FIRMISTO/v1/documents/$SECOND_ID/void" \
  -H "X-API-Key: $API_KEY" -H "Content-Type: application/json" \
  -d '{"reason": "Wrong price"}'
```

`POST /v1/documents/:id/send` sends a draft. If the state of the document does not allow a `send` or a `void`, the answer is `409` with the reason in `code` and the state in `data.status`, so a repeated request tells you where the document is. `POST /v1/documents/:id/remind` with `{"signer_ids": [...]}` emails the link again; without ids, to everybody whose turn it is. It needs [email](../README.md#email), and the same person can be reminded once in 5 minutes (`429` `too_soon`).

## Templates

A template is a PDF with roles and fields that you reuse. `POST /v1/templates` takes files the same way as a document: multipart with `file` parts and `data`, or JSON with `files[].content_base64`. Without files it makes an empty template.

```bash
TEMPLATE=$(curl -sS --fail-with-body "$FIRMISTO/v1/templates" \
  -H "X-API-Key: $API_KEY" \
  -F "file=@$PDF" -F 'data={"name": "Welcome letter"}')
TEMPLATE_ID=$(echo "$TEMPLATE" | jq -r .data.id)
```

Roles and fields are in `content`. You can draw them in the editor of the web app, or send them. An update needs the `revision` that you have read. `409` `template_changed` means somebody else has saved in between.

```bash
echo "$TEMPLATE" | jq '{
  revision: .data.revision,
  content: (.data.content
    | .roles = [{id: "client", name: "Client"}]
    | .fields = [
        {id: "full_name", type: "text", role_id: "client", name: "Full name", required: true,
         places: [{page_id: .pages[0].id, x: 0.1, y: 0.7, w: 0.4, h: 0.04}]},
        {id: "signature", type: "signature", role_id: "client", name: "Signature", required: true,
         places: [{page_id: .pages[0].id, x: 0.1, y: 0.8, w: 0.3, h: 0.06}]}
      ])
}' | curl -sS --fail-with-body -X PUT "$FIRMISTO/v1/templates/$TEMPLATE_ID" \
  -H "X-API-Key: $API_KEY" -H "Content-Type: application/json" --data-binary @-

curl -sS --fail-with-body "$FIRMISTO/v1/templates?limit=20" -H "X-API-Key: $API_KEY"
```

Make a document from a template with `template_id`. Without `send` it is a draft, which `PATCH` changes and `send` sends. Here the draft is only made and withdrawn:

```bash
DRAFT_ID=$(curl -sS --fail-with-body "$FIRMISTO/v1/documents" \
  -H "X-API-Key: $API_KEY" -H "Content-Type: application/json" \
  -d "{\"template_id\": \"$TEMPLATE_ID\", \"signers\": [{\"role_id\": \"client\", \"name\": \"Ann Lee\", \"email\": \"ann@example.com\", \"delivery\": \"link\"}]}" |
  jq -r .data.id)

curl -sS --fail-with-body -X PATCH "$FIRMISTO/v1/documents/$DRAFT_ID" \
  -H "X-API-Key: $API_KEY" -H "Content-Type: application/json" -d '{"title": "Welcome, Ann"}'

curl -sS --fail-with-body -X POST "$FIRMISTO/v1/documents/$DRAFT_ID/void" -H "X-API-Key: $API_KEY"
```

`GET` and `DELETE /v1/templates/:id`, copies, folders and page uploads are listed [in the README](../README.md#templates) and in `/v1/openapi.json`.

## Bulk sending from CSV

One template goes to every row of a CSV file, each person by email. A viewer and a key with the role `viewer` have no bulk sends: every route under `/v1/batches` answers them `403`. The server needs [email](../README.md#email). A server administrator sets it up under Settings, SMTP, or like this. The values below fit [Mailpit](https://mailpit.axllent.org) on your machine, which shows emails and delivers nothing:

```bash
curl -sS --fail-with-body -X PUT "$FIRMISTO/v1/server/settings/email" \
  -H "Authorization: Bearer $ACCESS_TOKEN" -H "Content-Type: application/json" \
  -d "{\"smtp_host\": \"${SMTP_HOST:-localhost}\", \"smtp_port\": \"${SMTP_PORT:-1025}\", \"smtp_tls\": \"none\", \"smtp_auth\": \"none\", \"from_email\": \"sign@example.com\", \"from_name\": \"Firmisto\"}"
```

The file has a header and up to 1,000 rows, at most 2 MB. The delimiter is a comma, a semicolon or a tab. A file that is not UTF-8 gets `422` `csv_encoding`: send it again with the form field `encoding` set to `windows-1251` or `windows-1252`.

Upload it with the template:

```bash
printf 'name,email,full name\nAnn Lee,ann@example.com,Ann Lee\nBob,bob@,Bob\n' > people.csv

BATCH=$(curl -sS --fail-with-body "$FIRMISTO/v1/batches" \
  -H "X-API-Key: $API_KEY" \
  -F template_id="$TEMPLATE_ID" -F file=@people.csv)
BATCH_ID=$(echo "$BATCH" | jq -r .data.id)
echo "$BATCH" | jq '.data | {columns, targets: [.targets[].key]}'
```

Then say which column gives what. `targets[].key` lists what a template needs: `signer.<role>.name` and `signer.<role>.email` are required, then `signer.<role>.phone` and `field.<field id>`. Columns count from 0. `options` can set `message`, `locale`, `expires_at` and `reminder_days` for all documents. Every row is checked, nothing is sent yet:

```bash
curl -sS --fail-with-body -X PUT "$FIRMISTO/v1/batches/$BATCH_ID/mapping" \
  -H "X-API-Key: $API_KEY" -H "Content-Type: application/json" \
  -d '{"mapping": {"signer.client.name": 0, "signer.client.email": 1, "field.full_name": 2}, "options": {"message": "Please sign"}}'

curl -sS --fail-with-body "$FIRMISTO/v1/batches/$BATCH_ID/rows?state=invalid" -H "X-API-Key: $API_KEY"
curl -sS --fail-with-body -o wrong-rows.csv "$FIRMISTO/v1/batches/$BATCH_ID/result.csv?state=invalid" -H "X-API-Key: $API_KEY"
```

Start sends the ready rows in the background and leaves the wrong ones out. `counts` shows `sent`, `ready`, `invalid`, `failed` and `cancelled`.

An organization sends one bulk send at a time. While one runs, `start` of another answers `409` `batch_running`, with the `id` and `file_name` of the running one in `data`. `data` is `null` if that one ended in the same instant. Wait until it is `done`, or cancel it.

```bash
curl -sS --fail-with-body -X POST "$FIRMISTO/v1/batches/$BATCH_ID/start" -H "X-API-Key: $API_KEY"

for attempt in $(seq 60); do
  STATE=$(curl -sS --fail-with-body "$FIRMISTO/v1/batches/$BATCH_ID" -H "X-API-Key: $API_KEY" | jq -r .data.state)
  if [ "$STATE" = done ]; then break; fi
  sleep 2
done
test "$STATE" = done

curl -sS --fail-with-body -o result.csv "$FIRMISTO/v1/batches/$BATCH_ID/result.csv" -H "X-API-Key: $API_KEY"
curl -sS --fail-with-body "$FIRMISTO/v1/batches" -H "X-API-Key: $API_KEY"
```

`POST /v1/batches/:id/cancel` stops the rows that have not gone yet. Documents that were sent stay, and each can be voided. In the CSV files a cell that a spreadsheet could read as a formula starts with an apostrophe, and the next upload takes it off.

Firmisto erases the column names and the cells and errors of the rows 30 days after a bulk send ends (`done` or `cancelled`), and 30 days after the upload of one that was never started. Download `result.csv` before that. The bulk send, its counts and its documents stay. `data_erased_at` in a bulk send, in the list and alone, is then the time of the erasure; until then it is `null`. Afterwards `columns` and `sample` are `[]`, the `data` and `errors` of the rows are empty, and `result.csv` has only `row`, `status`, `document_id` and `error`, the last one empty. For a bulk send that was never started, `mapping` and `cancel` answer `409` `batch_erased`. So does `start` if the columns were chosen, and `batch_state` if they were not.

## Export of the archive

An owner, an administrator or a key with the role `admin` can build one ZIP with documents and templates. `states` picks `completed`, `sent`, `declined`, `expired`, `voided` and `draft`. `from` and `to` are days of creation as `YYYY-MM-DD` in the time zone of the organization, both included, and empty means no limit.

```bash
EXPORT_ID=$(curl -sS --fail-with-body "$FIRMISTO/v1/exports" \
  -H "X-API-Key: $API_KEY" -H "Content-Type: application/json" \
  -d '{"states": ["completed"]}' | jq -r .data.id)

for attempt in $(seq 60); do
  EXPORT=$(curl -sS --fail-with-body "$FIRMISTO/v1/exports/$EXPORT_ID" -H "X-API-Key: $API_KEY")
  STATE=$(echo "$EXPORT" | jq -r .data.state)
  if [ "$STATE" = ready ] || [ "$STATE" = failed ]; then break; fi
  sleep 2
done
test "$STATE" = ready

curl -sS --fail-with-body -o archive.zip "$FIRMISTO/v1/files/$(echo "$EXPORT" | jq -r .data.file_id)" -H "X-API-Key: $API_KEY"
```

To hand the download to a browser, use `data.url` of a ready export. It is relative to the address of the server, needs no sign-in, and you have one minute to start the download. It does not resume: after a break, ask for the export again and take the new `url`. Whoever has the address can download the archive, so do not log or share it. Only `GET /v1/exports/:id` gives it.

```bash
URL=$(curl -sS --fail-with-body "$FIRMISTO/v1/exports/$EXPORT_ID" -H "X-API-Key: $API_KEY" | jq -r .data.url)
curl -sS --fail-with-body -o archive.zip "$FIRMISTO$URL"
```

One export of an organization is built at a time (`409` `export_in_progress`), and at most 3 are ready to download (`409` `export_limit`): delete one, or wait until it expires. With an `Idempotency-Key` such a `409` is repeated for 24 hours, so use a new key after you have deleted an export. An export is `pending`, `running`, `ready`, `expired` or `failed`; `error` of a failed one is `storage`, `file_damaged` or `failed`. A ready one can be downloaded for 7 days, until `expires_at`. `DELETE` also stops a build that runs.

The archive has `index.csv`, `SHA256SUMS`, the templates with their pages and a `README.txt` that says how to check it without Firmisto. Each document has a folder with `events.json`, `fields.json` and attachments, and with the signed PDF or, for a document that is not finished, its pages, one PDF each and not filled in. If a person asked for the export, Firmisto emails them when it is ready. A key gets no email.

```bash
curl -sS --fail-with-body "$FIRMISTO/v1/exports" -H "X-API-Key: $API_KEY"
curl -sS --fail-with-body -X DELETE "$FIRMISTO/v1/exports/$EXPORT_ID" -H "X-API-Key: $API_KEY"
```

## Brand of an organization

Every organization has a brand: a name, a logo, a color and the sender of its emails. Owners and administrators change it at `/settings/brand`, or through these routes, which also take an API key with the role `admin`.

| Request | What it does |
| --- | --- |
| `GET /v1/settings/branding` | `branding` with the five values below, `organization_name`, `logo_file_id` and `logo`, the picture as a data URL |
| `PUT /v1/settings/branding` | Replaces the five values. One that is not sent is cleared |
| `PUT /v1/settings/branding/logo` | A multipart form with `file`: PNG or JPEG, at most 1 MB and 2000 x 2000 pixels. It is stored written anew, at most 400 pixels high. Anything else gets `422` `logo_invalid` |
| `DELETE /v1/settings/branding/logo` | Deletes the logo |

```json
{
  "branding": {
    "name": "Acme",
    "color": "#0f766e",
    "sender_name": "Acme Contracts",
    "reply_to": "contracts@acme.example",
    "email_footer": "Acme Ltd, 1 Main Street"
  }
}
```

An empty `name` means the name of the organization, an empty `color` the colors of Firmisto. `color` is `#rrggbb`.

The brand shows in three places:

- The signing page has the logo and the name at the top, and the color on the main button and the line of signatures. Error messages stay red.
- Emails to signers have the logo inside the message. They come from the address of the server with `sender_name`, or else the brand name, as the sender. Replies go to `reply_to`, or else to the person who made the document. Emails about an account, such as an invitation to the organization, stay those of Firmisto.
- The page of signatures in the finished PDF has the logo, the name and the color as they were when the document was completed. A later change does not touch it.

All three say "Signed via Firmisto".

### In the answer to the signer

`GET /v1/sign/:token` has `brand` in every state of the document, as the brand is now:

```json
{
  "brand": {
    "name": "Acme",
    "color": "#0f766e",
    "text_color": "#ffffff",
    "logo": "/v1/sign/<token>/logo"
  }
}
```

`name` is always there. `color` and `text_color` are missing without a color, `logo` without a logo. `text_color` is white or black, whichever is easier to read on `color`.

`GET /v1/sign/:token/logo` returns the picture, `image/png` or `image/jpeg`. It needs no sign-in, only the link: an unknown or replaced one answers `404`, and so does an organization without a logo. It counts against the [request limit](API_AUTHENTICATION.md#rate-limiting) of the signing page.

## Errors

| Status | `code` | What happened |
| --- | --- | --- |
| 400 | `validation_failed` | A request that cannot be read or lacks something |
| 401 | `unauthorized` | No key, or a wrong one |
| 403 | `forbidden` | The role of the key is too low |
| 404 | `not_found` | Nothing here, or it belongs to another organization |
| 409 | `idempotency_in_progress` | The first request with this `Idempotency-Key` still runs |
| 409 | `file_not_ready`, `seal_failed` | The signed PDF, see [step 4](#4-download-the-signed-pdf) |
| 409 | `not_sent`, `already_sent`, `completed`, `declined`, `expired`, `voided` | The state of the document forbids it |
| 409 | `batch_state`, `batch_running`, `batch_erased` | The state of the bulk send, another one is running, or its data is erased |
| 409 | `export_in_progress`, `export_limit`, `webhook_disabled` | An export is being built, 3 are ready, or the webhook is switched off |
| 413 | `validation_failed` | The request is too large |
| 422 | `fields_invalid` | `data.fields` has a text for each wrong field |
| 422 | `idempotency_key_reused` | The key belongs to another request |
| 422 | `pdf_*`, `csv_invalid`, `csv_encoding` | A file cannot be used |
| 429 | `rate_limited`, `too_soon` | Wait for `Retry-After` seconds |
| 503 | `email_not_configured` | The action sends email and none is set up |
| 503 | `rate_limited` | Others wait for the one slot that processes a large file |

The other codes are in [Error codes](API_AUTHENTICATION.md#error-codes).
