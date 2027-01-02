# Free features

Everything in the table below is in Firmisto now and stays free. There is no license key, no paid edition of these features and no limit on the number of documents or users.

| Feature | What you get | Where |
| --- | --- | --- |
| Documents | Send any number of documents to be signed, from the web app or the API | `/documents` |
| Users | Invite any number of people | `/organizations` |
| PDF seal, your certificate | A finished PDF is sealed at level PAdES B-B, or B-T with a time service. The certificate can be your own | [The seal](../README.md#the-seal-of-a-finished-pdf). Your certificate and the time service are set through the API |
| PDF check | Anybody can check a signed PDF on a public page | `/verify` |
| Signing flow | Signing in order or all at once, refusal, deadline, reminders | `/documents`, `/settings/documents` |
| Journal | The history of a document, linked by a chain of hashes, [with limits](API_AUTHENTICATION.md#journal-of-a-document) | the page of a document |
| Brand | Your logo, colors and sender name | `/settings/brand` |
| Roles | Owner, administrator, member who edits, viewer who only reads | `/organizations` |
| OpenID Connect sign-in | Sign in through one provider of your own | [OIDC.md](OIDC.md) |
| Two-factor authentication | A code from an app and recovery codes | `/settings/security` |
| API | The whole API, including a document made from your file | [API.md](API.md) |
| Webhooks | Calls to your server, with a log of deliveries | `/settings/webhooks` |
| Embedded signing | The signing page inside your own site | [EMBEDDED_SIGNING.md](EMBEDDED_SIGNING.md) |
| Bulk sending | One template to the people of a CSV file, up to 1,000 in a list | `/documents/import` |
| Conditional fields | Fields shown, hidden or required by other answers | [CONDITIONAL_FIELDS.md](CONDITIONAL_FIELDS.md) |
| Import of fields | Fields of a PDF form and [tags in the text](TEXT_TAGS.md) become fields | `/templates` |
| Export of the whole archive | PDFs, journals and the answers in the fields, in one ZIP | `/settings/exports` |
| Organizations | Several organizations on one server, kept apart from each other | `/organizations` |

Technical limits, such as the rate limits of requests and the size of a PDF file, are in the [README](../README.md).

## What this promise is

It is a promise about these features, not about support. Nobody owes you an answer or a fix by a certain date.

If a feature in the table ever has to change, for example because a service that it needs closes, the change and its reason are announced in [CHANGELOG.md](../CHANGELOG.md) and in an issue of the repository before the release that makes it. A version that you already have keeps working, and its license does not change.

Features that are not in the table are not promised, neither as free nor as paid.
