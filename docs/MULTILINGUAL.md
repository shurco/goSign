> Status: not working end to end yet. See the roadmap in README.

# Multilingual Support (i18n)

**Last Updated**: 2026-12-31

## Overview

The web app and the signing page come in 7 languages: English (en), Russian (ru), Spanish (es), French (fr), German (de), Italian (it) and Portuguese (pt). There is no right-to-left layout.

## The language of a page

The web app takes the language that the user chose in Settings -> Profile and keeps it in the browser (`locale` in localStorage). Before a choice it takes the language of the browser, or English if Firmisto does not have that one.

The signing page has a choice of its own (`signing_locale`), so a signing link in German does not turn the web app of the same browser German.

A field can have a label per language in `translations`. The signing page shows the one of its language.

## Texts in the code

The texts are in `web/private/src/lib/i18n/locales/<language>.json`.

```svelte
<script lang="ts">
  import { d, t } from "@/i18n/index.svelte";
</script>

<h1>{t("docs.title")}</h1>
<p>{t("library.templates", { count })}</p>
<span>{d(createdAt)}</span>
```

`d` writes a date in the language of the interface. Use `Intl` with `getLocale()` for anything else that depends on the language.

A text that changes with a number is an object with the forms of `Intl.PluralRules`:

```json
"documentsCount": { "one": "{count} document", "other": "{count} documents" }
```

`count` must be a number. English and German need `one` and `other`; Russian needs `one`, `few`, `many` and `other`; Spanish, French, Italian and Portuguese need `one`, `many` and `other`.

`bun run test` fails if the 7 files differ in keys or placeholders, if a plural form is missing, if the code reads a key that is not in the files, or if the files have a key that no code reads. A key can also be put together in the code, such as `` t(`docs.state.${status}`) ``. Where such a start covers keys that are not all meant, list the possible parts in `COMPUTED` in `locales.spec.ts`.

## Emails

The 11 emails exist in the 7 UI languages. `internal/mail/templates/<name>.html` has the markup of an email, and `internal/mail/templates/locales/<language>.json` all texts of a language. A text goes to the place with its key, for example `[[greeting]]`. `base.html` is the frame around all the others. The four emails that let people in share `sign_in.html`: there `[[.intro]]` is `verify_email.intro` in one email and `org_invite.intro` in another.

To add a language to the emails, copy `en.json` to a file with the code of the language and translate the texts. Keep the keys, the variables like `{{.RecipientName}}` and the tags. A missing or an unknown key stops the server at the start, and `go test ./internal/mail` compares the variables and tags with English.

| Name | Sent when | Can be replaced |
|------|-----------|-----------------|
| `base` | Frame of every email | Yes |
| `invitation` | A signer gets a document | Yes |
| `reminder` | A signer has not signed yet | Yes |
| `completed` | Everybody has signed. The signers and the author get it | Yes |
| `declined` | A signer has declined. Only the author gets it | Yes |
| `expired` | The deadline has passed. Only the author gets it | Yes |
| `verify_email`, `password_reset`, `change_email`, `org_invite` | A person signs up, forgets the password, changes the address or is invited to an organization | No, and they always have the built-in frame and the name Firmisto |
| `email_changed` | The address was changed. The notice goes to the old one, without a link | No, like the four above |

The test email of the settings and the SMS about a finished document are always in English.

### Which text is sent

1. The text of the organization in the language of the recipient.
2. The built-in text in this language.
3. The text of the organization in its own language, if Firmisto has no emails in the language of the recipient.
4. The built-in English text.

If the language of the recipient is not known, the language of the organization takes its place. Emails about a document have the language of the document: `locale` in `POST /v1/documents`, or else the language of the organization. The web app does not send `locale`. `en-US` counts as `en`. The frame has the language of the text.

### Writing a template

Owners and administrators change the texts at `/settings/emails`, API keys with `PUT /v1/settings/email/templates/:name?locale=`. `DELETE` on the same address brings back the built-in text.

The text of an email is HTML between `{{define "content"}}` and `{{end}}`. The frame is a whole HTML page with `{{template "content" .}}` in the place of the text. This place must be visible and outside of every `{{if}}`. An `invitation` and a `reminder` need `{{.SigningLink}}`, also when the other variables are empty. The link must stand there as it is: inside the address of a click tracker, such as `https://track.example/?u={{.SigningLink}}`, it does not count. An empty subject means the built-in one.

```html
{{define "content"}}
<p>Hello {{.RecipientName}},</p>
<p><a href="{{.SigningLink}}">Sign {{.DocumentName}}</a></p>
{{if .ExpiresAt}}<p>Until {{.ExpiresAt}}</p>{{end}}
{{end}}
```

- Variables: `.RecipientName`, `.DocumentName`, `.SigningLink`, `.ExpiresAt`, `.SenderName`, `.CustomMessage`, `.SignerName`, `.Reason`. A variable without a value is an empty text. In `completed`, `.SigningLink` opens the page where the signer downloads the document. The emails to the author have no link. `.SignerName` and `.Reason` have a value only in `declined`.
- Brand of the organization: `.Branding.CompanyName`, `.Branding.PrimaryColor`, `.Branding.TextColor`, `.Branding.LogoURL`, `.Branding.LogoWidth`, `.Branding.EmailFooterText`. The logo is inside the email, `.Branding.LogoURL` points to it. Firmisto adds the line "Signed via Firmisto" below every email of an organization, whatever the frame is.
- Conditions: `{{if}}`, `{{else if}}` and `{{else}}` with `and`, `or`, `not`, `eq` and `ne`. Loops, own variables and other functions are refused.
- A template and the finished email can have up to 256 KB each, a subject 255 characters.
- A template can have up to 20,000 `<`, up to 1,000 `\` and backticks together (also when written as `&#92;` or `&#96;`), and up to 32 KB without a `<`. Reading more than that would keep the server busy for seconds. Images belong on a web server, because an image inside the HTML (`data:`) soon reaches the last limit.

Firmisto checks a text before it is saved and answers `email_template_invalid` with the line of the mistake. If a saved text does not work when an email is sent, or an `invitation` or a `reminder` comes out without the signing link, the built-in one goes out and the reason is in the log.

## API Endpoints

### Get Available Locales
```bash
GET /v1/settings/i18n/locales
```

### Update User Locale
```bash
PATCH /v1/users/me
Content-Type: application/json

{
  "locale": "ru"
}
```

### Update Organization Locale
```bash
PUT /v1/organizations/{organization_id}
Content-Type: application/json

{
  "locale": "en"
}
```

## Adding New Languages

1. Copy `en.json` in `web/private/src/lib/i18n/locales/` to a file with the code of the language and translate the texts.
2. Add the language to `SUPPORTED_LOCALES` in `web/private/src/lib/i18n/index.svelte.ts`.
3. Add its emails, see [Emails](#emails).
