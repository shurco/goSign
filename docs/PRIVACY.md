# Privacy

This page is about the software. Whoever runs a Firmisto server is responsible for the data on it.

## No telemetry

The server, the worker and the web app send nothing to the authors of Firmisto. They have no usage statistics, no crash reports and no check for updates. The web app loads its scripts and fonts from your server only.

## Your documents train no models

Firmisto sends documents, their texts and the data of signers to no AI service, and no model is trained on them. It has no code that talks to such a service.

## Every connection to another host

A Firmisto server talks to its own PostgreSQL, Redis and worker, and to the addresses below. Most of them exist only after somebody has set them up. Each also needs DNS to find its host.

| Where | When | What goes there | How to switch it off |
| --- | --- | --- | --- |
| `trustlist.adobe.com` | The worker, once a day. On from the start | A request for two public lists of trusted certificates. Nothing about you | Set `FIRMISTO_TRUST_LIST_DOWNLOAD=false`. Lists that were downloaded before stay in use and get old. Without any, the check of a PDF does not look the issuer up and says so; its best answer for a signed file is then `untrusted` |
| OCSP and CRL addresses written in certificates | The server, when somebody checks a PDF on `/verify`. On from the start | The serial number of the certificate and hashes of its issuer. Not the document | Set `FIRMISTO_REVOCATION_CHECK=false`. The check then says that revocation was not checked (`unconfirmed`), unless the file itself carries a signed answer of the issuer |
| Your mail server | After SMTP is set up: emails from the worker, test and status check from the server | The emails, with names, addresses and signing links | Clear the server name at `/settings/smtp` |
| `api.twilio.com` | After SMS is turned on: the notice about a completed document, and the test | The phone number of the signer and the text with the download link | Turn SMS off at `/settings/sms` |
| Your time service (TSA) | After its address is set: when a finished PDF is sealed | A hash of the signature. Not the document | Send an empty `url` with `PUT /v1/server/settings/tsa` |
| Your OpenID Connect provider | After it is set up: at sign-in and its test | What OpenID Connect sends to sign a user in | Clear the provider address at `/settings/oidc` |
| Your S3 storage | After S3 is chosen: new files go there and are read from there | The files of organizations | Choose the disk of the server at `/settings/storage`. Files already in S3 stay there, and are still read from there |
| `download.maxmind.com` and the storage it redirects to, or your own link | After a MaxMind license key or a link is saved: the worker, twice a week | Your license key, to MaxMind only. No address of a signer | Delete the key and the link at `/settings/geolocation` |
| Addresses of webhooks | After an organization adds a webhook: on its events | Data of documents and signers | Delete the webhook at `/settings/webhooks`. Private network addresses are closed unless `FIRMISTO_ALLOWED_PRIVATE_NETS` opens them |
| Let's Encrypt or another certificate authority | Only with the `tls` profile of `compose.yaml`: Caddy gets the certificate of your server | The host name of your server | Do not use the profile and put your own proxy in front |

The place of a signer, if geolocation is on, is looked up in the downloaded database on your server. Their IP address goes nowhere.

Installing and building Firmisto downloads images and packages from their registries. That is not the running server.

The "Source code" link of the web app opens another site only when somebody clicks it. Pages that show the signing page in a frame are the sites you list at `/settings/embed`.
