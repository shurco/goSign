# API Authentication & Rate Limiting

## Overview

The system supports two authentication methods:
1. **JWT tokens** - for web interface users
2. **API keys** - for external integrations and automation

Requests are rate limited, also those that need no login, see [Rate Limiting](#rate-limiting).

## JWT Authentication

### First User

A server without users writes a link `…/setup#token=…` into its log at every start. The page behind the link creates the first user. It needs the token of the link:

```http
POST /v1/auth/setup
Content-Type: application/json

{
  "token": "the token of the link",
  "email": "admin@example.com",
  "password": "SecureP@ssw0rd123",
  "first_name": "Ada",
  "last_name": "Admin"
}
```

This user administers the server and is verified at once, so a new server needs no email settings. A wrong token, and any token once the server has a user, answers `400` with `token_invalid`. The token comes from `GOSIGN_SECRET_KEY` and from the database, so it is the same at every start and on every replica. A token from the log of another database, or of one that was wiped, does not work. A browser does not send the part of an address after `#`, so no proxy can log the token.

### Who Can Register

Registration is closed: after the first user, a new person needs an [invitation](#invitations). A server administrator can let anybody register, and close it again:

```http
PUT /v1/server/settings/registration
Content-Type: application/json

{"mode": "open"}
```

`mode` is `invite`, the default, or `open`. `GET` on the same address returns it. In the web app it is under Settings, Registration. While it is `open`, `GET /v1/auth/methods` has `"registration": true` and the sign-in page offers to create an account. The setting does not change who [signs in through a provider](OIDC.md).

Closed registration does not mean that a server administrator approves every account. Every user owns a personal organization and can invite people to it, and an invited person gets an account.

### User Registration

```http
POST /v1/auth/signup
Content-Type: application/json

{
  "email": "user@example.com",
  "password": "SecureP@ssw0rd123",
  "first_name": "John",
  "last_name": "Doe"
}
```

**Response:**
```json
{
  "success": true,
  "message": "Registration successful. Please check your email to verify your account.",
  "data": {
    "user_id": "uuid"
  }
}
```

The optional field `invitation_token` is the token from the link of an [invitation](#invitations). If the invitation is for the same address, the email is verified at once and the user is in the organization, so email settings are not needed.

In any other case the sign-up depends on [who can register](#who-can-register). With closed registration it answers `403`: `registration_closed` without a token, `invitation_invalid` or `invitation_email_mismatch` with one. With open registration it is an ordinary sign-up, which answers `503` until email is configured, and `data.invitation` of the answer says what became of the token:

| Value | Meaning |
| --- | --- |
| `accepted` | The user is in the organization and can sign in now |
| `invitation_email_mismatch` | The invitation is for another address and stays open |
| `invitation_invalid` | The invitation is unknown, expired, revoked or already used |

### Sessions

A sign-in opens a session. It has two tokens:

- The access token is in the answer. It goes into `Authorization: Bearer` and lives 15 minutes.
- The refresh token is in the cookie `gosign_refresh`, which renews the access token. No answer has it, so a script on a page cannot read it.

The cookie is `HttpOnly`, `SameSite=Strict` and has the path `/v1`. With `https` in `GOSIGN_APP_URL` it is also `Secure`. A program keeps it in a cookie jar, as the [example](#renew-and-sign-out-with-curl) below does.

A session ends after 7 days without a renewal, and 30 days after the sign-in however often it was renewed. The database keeps a hash of the refresh token.

### Getting a Token

```http
POST /v1/auth/signin
Content-Type: application/json

{
  "email": "user@example.com",
  "password": "password"
}
```

**Response:**
```http
Set-Cookie: gosign_refresh=eyJhbGc...; path=/v1; HttpOnly; SameSite=Strict
```
```json
{
  "success": true,
  "data": {
    "access_token": "eyJhbGc...",
    "token_type": "Bearer"
  }
}
```

### Two-Factor Authentication

With two-factor authentication on, the right email and password give no session yet:

```json
{
  "success": true,
  "message": "2FA code required",
  "data": {
    "two_factor": true,
    "challenge": "K7Q2..."
  }
}
```

The second request has the six digits from the app, or a recovery code. It answers like a sign-in, with the access token and the cookie:

```http
POST /v1/auth/2fa/challenge
Content-Type: application/json

{
  "challenge": "K7Q2...",
  "code": "123456"
}
```

A challenge lasts 5 minutes and works once. Five wrong codes end it, and so does a change of the password. An ended challenge answers 400 `sign_in_expired`: sign in with the password again. A wrong code answers 400 `invalid_2fa_code` and counts as a failed sign-in.

The server takes the code of the current 30 seconds and of the step before or after it. It takes each code once, so a second sign-in within the same 30 seconds has to wait for the next code.

A signed-in user manages their own two-factor authentication, on the security page of the web app or with these requests, which take `Authorization: Bearer`:

| Route | Body | Answer |
| --- | --- | --- |
| `POST /v1/auth/2fa/setup` | `password` | `secret` and `qr_code`, a PNG as a data URL. The secret waits 10 minutes for its first code |
| `POST /v1/auth/2fa/enable` | `password`, `code` from the app | `recovery_codes`, ten of them |
| `POST /v1/auth/2fa/disable` | `password`, `code` | |
| `POST /v1/auth/2fa/recovery-codes` | `password`, `code` | ten new `recovery_codes`. The old ones stop working |

`setup` and `enable` answer 400 while it is on already. `enable` and `disable` close the other sessions of the user. For `disable` and `recovery-codes` the `code` can be a recovery code. Each recovery code works once, and the server shows them only in these two answers. `GET /v1/users/me` counts the unused ones in `user.recovery_codes_left`. The user gets an email when two-factor authentication is turned on or off, when a recovery code is used and when new ones are made. Five wrong codes at sign-in within a day also send one, at most once a day. An account without a password answers 400 `password_not_set`, see [Sign-in through OIDC](#sign-in-through-oidc).

For a lost phone with no recovery codes left, whoever runs the server turns it off with [`reset-2fa`](../README.md#lost-phone).

### Refreshing a Token

```http
POST /v1/auth/refresh
Cookie: gosign_refresh=eyJhbGc...
```

The answer has a new access token, as after a sign-in, and a new refresh token in the cookie. A refresh token renews the session once.

Several tabs of a browser share the cookie and may send the same token at once. For 30 seconds after a renewal, the token before the current one still gets an access token, without a new cookie. Later, that token or any older one means that somebody has a copy of it: the session ends and the answer is 401 `token_invalid`.

`/v1/auth/signin`, `/refresh` and `/signout` answer 403 to a browser on a page of another site. They accept the `Origin` of the server itself, of `GOSIGN_APP_URL` and of `GOSIGN_CORS_ALLOWED_ORIGINS`. A program sends no `Origin`.

### Using a Token

```http
Authorization: Bearer <jwt_token>
```

### Characteristics
- **Signature**: HS256

| Claim | Value |
| --- | --- |
| `typ` | `access` or `refresh`. One is not accepted in place of the other |
| `sub` | User id |
| `org` | Id of the organization the access token works in |
| `sid` | Id of the session. The token works while the session does |
| `jti` | Random id of the token |

Refresh tokens from before sessions are refused, so everybody signs in once after the update.

### List and Close Sessions

```http
GET /v1/users/me/sessions
Authorization: Bearer <jwt_token>
```

Each item has `id`, `user_agent`, `ip`, `method` (`password` or `oidc`), `created_at`, `last_seen_at` (the last renewal), `expires_at` and `current`. While the server has a geolocation database that knows the address, an item also has `city`. The last used comes first, and it answers like every [list](#lists). API keys are not sessions.

`DELETE /v1/users/me/sessions/{id}` closes one session, also the current one. `DELETE /v1/users/me/sessions` closes all but the current one. A closed session stops at its next request.

### Organization Context
Every session works in one organization, and a refresh keeps it. If the user is no longer a member of that organization, the refresh returns a token for the personal one.

To work in another organization, any member can switch to it:
```http
POST /v1/organizations/{organization_id}/switch
Authorization: Bearer <jwt_token>
```

The answer has an access token for that organization, and the session stays there after a refresh. The next sign-in opens the same organization. `GET /v1/organizations` lists the organizations of the user, `GET /v1/users/me` shows the current one.

A deleted organization is closed for its members and API keys at the next request, and its webhooks stop. Signers can still open their links, sign and download the finished PDF.

### Leaving and handing over

Anyone can leave the organization of their token. To give it to another member, an owner sends the id of that membership, as `GET /v1/members` lists it. The member becomes an owner and the caller an administrator.

```http
POST /v1/members/leave
Authorization: Bearer <jwt_token>
```

```http
POST /v1/members/transfer
Authorization: Bearer <jwt_token>
Content-Type: application/json

{
  "member_id": "<membership id>"
}
```

The last owner cannot leave (409 `last_owner`), so they transfer the ownership first. A personal organization stays with its person: both requests answer them 409 `personal_organization`. `DELETE /v1/members/{id}` removes somebody else and needs the right to manage members. API keys can do none of the three.

### Invitations

An administrator or an owner invites a person into the current organization. Only an owner invites administrators.

```http
POST /v1/members/invitations
Authorization: Bearer <jwt_token>
Content-Type: application/json

{
  "email": "ann@example.com",
  "role": "member"
}
```

The server emails a link `/invite#token={token}`, which works for 7 days. The token is only in that email: no answer has it, and the database keeps its hash. The same request for the same address sends a new link, and the old one stops working. A link also stops working when whoever sent it may not give its role any more: they were removed, left or were demoted. Only an owner revokes or replaces the invitation of an administrator. `GET /v1/members/invitations` lists the open invitations, `DELETE /v1/members/invitations/{id}` revokes one.

If the answer is an error, nobody was invited: 409 `already_member` or 503 `email_not_configured`. The worker sends the email after the answer, so a mail server that is down causes no error here.

This request needs no login and does not use the invitation up:

```http
POST /v1/invitations/preview
Content-Type: application/json

{
  "token": "token-from-the-link"
}
```

It returns `organization_name`, `role`, `invited_by` (a name), `email` (the invited address) and `expires_at`. The person accepts after signing in with that address:

```http
POST /v1/invitations/accept
Authorization: Bearer <jwt_token>
Content-Type: application/json

{
  "token": "token-from-the-link"
}
```

The answer has an access token for the new organization, like the switch above, with `organization_id` and `already_member`. A person who was already a member keeps the role. If the answer has no token, the person is a member too, but the server could not move the session: they have to sign in again. The errors are 403 `invitation_email_mismatch` and 404 `invitation_invalid`.

## API Key Authentication

### Creating an API Key

```http
POST /v1/settings/api
Authorization: Bearer <jwt_token>
Content-Type: application/json

{
  "name": "Production Integration",
  "role": "member",         // viewer (default), member or admin
  "expires_at": 1893456000  // Unix timestamp in the future (optional)
}
```

**Response (save the key - it won't be shown again!):**
```json
{
  "success": true,
  "message": "API key created successfully. Save this key securely - it won't be shown again.",
  "data": {
    "key": "gs_live_abc123...wxyz",  // Save this value!
    "api_key": {
      "id": "uuid",
      "organization_id": "uuid",
      "name": "Production Integration",
      "enabled": true,
      "role": "member",
      "hint": "wxyz",
      "expires_at": "2030-01-01T00:00:00Z",
      "created_at": "2024-12-01T00:00:00Z"
    }
  }
}
```

### Using an API Key

```http
X-API-Key: gs_live_abc123...wxyz
```

A key works in the organization it was created in, with the rights of its role:

| Role of the key | What it can do |
| --- | --- |
| `viewer` | Read templates, documents, events, counters, the organization and its members |
| `member` | Also create, change, send and void documents and templates, read and send bulk sends from CSV files, and see the signing links |
| `admin` | Also manage webhooks, branding and email templates, and export the archive |

A key cannot have a role above the role of whoever makes it. Keys that were made before roles have `admin`.

A key cannot manage API keys or members, change the organization or use the routes of a person (`/v1/users/me`, the list of organizations, favorites, 2FA). These answer 403.

A document that a key creates has no author. The list of documents, the counters, the events and the finished PDF cover the whole organization, for keys and for members.

Whoever has a signing link can sign. Only `POST /v1/documents/:id/signers/:signer_id/link` gives one, to a member, an administrator, an owner or a key with the role `member` or `admin`.

### Managing API Keys

Owners and administrators of the organization manage its keys, with a JWT token.

#### List Keys
```http
GET /v1/settings/api
Authorization: Bearer <jwt_token>
```

The list has the `role` of each key and its `hint`, the last four characters, which is empty for an old key. It answers like every [list](#lists).

#### Enable / Disable Key
```http
PATCH /v1/settings/api/{id}
Authorization: Bearer <jwt_token>
Content-Type: application/json

{"enabled": false}
```

#### Delete Key
```http
DELETE /v1/settings/api/{id}
Authorization: Bearer <jwt_token>
```

## Lists

A list of documents, their signers and journal, templates, folders, webhooks, events or API keys answers with a part of it:

```json
{
  "success": true,
  "data": {
    "items": [],
    "next_cursor": ""
  }
}
```

`limit` says how many items a part has, at most 100. Send `next_cursor` back as `cursor` to get the next part. It is empty at the end of the list. Documents, templates and events give 20, 20 and 10 items without a `limit`, the other lists 100. A cursor belongs to the list, the filters and the order that it came with.

The part begins after the last item of the one before, so what is added to a list in the meantime does not move it. Templates in the default order, the last changed first, are the exception: a template that changes between two requests moves.

## Rate Limiting

### Limits

| Requests | Counted per | Limit |
| --- | --- | --- |
| Failed sign-ins (wrong password or 2FA code) | email address and client | 10 in 15 minutes |
| Failed sign-ins | email address | 50 in an hour |
| `POST /v1/auth/signin` | client | 20 a minute |
| `POST /v1/auth/2fa/challenge` | client | 20 a minute |
| `POST /v1/auth/signup` | client | 20 a minute |
| `POST /v1/auth/setup` | client | 20 a minute |
| `GET /v1/auth/oidc/login`, `/callback` and `POST /v1/auth/oidc/exchange`, each | client | 20 a minute |
| `GET /v1/auth/methods` | client | 60 a minute |
| `POST /v1/auth/refresh` | user of the token in the cookie, or client if the token is not valid | 60 a minute |
| `POST /v1/auth/verify-email`, `/change-email` and `/password/reset`, together | client | 20 a minute |
| `POST /v1/auth/password/forgot` | client | 30 in an hour |
| `POST /v1/auth/password/forgot` | email address | 5 in an hour |
| Emails with a new verification link after a sign-in | email address | 5 in an hour |
| `/v1/auth/2fa/*` without `challenge`, `/v1/users/me/password` and `/v1/users/me/email`, together | user | 10 in 15 minutes |
| Links for a change of the email address | user, and also the new address | 5 in an hour |
| `POST /v1/members/invitations` | organization | 50 in an hour |
| `POST /v1/invitations/preview` | client | 60 a minute |
| `/v1/sign/*` and `/embed/*`, together | client | 60 a minute |
| `POST /v1/verify/pdf` | client | 10 a minute, one file at a time |
| `GET /v1/verify/documents/:id` | client | 60 a minute |
| Everything that needs a sign-in or an API key | user, or organization of the key | 100 a minute |
| Changes and test sends under `/v1/settings` and `/v1/server/settings` | user, or organization of the key | 10 a minute |

The last two rows count every group of routes apart: `/v1/templates` has its own 100 requests, `/v1/documents` too. The same holds for `/v1/settings` and `/v1/server/settings`.

A client is an IPv4 address or an IPv6 network `/64`. Behind a proxy, set `GOSIGN_TRUSTED_PROXIES`, or all visitors count as one client. With `compose.yaml`, visitors who come to Caddy over IPv6 can all have the address `10.21.0.1`: they share the limits of one client, and ten wrong passwords of one of them block that account for the others for 15 minutes.

A successful sign-in clears the failures of the first row. A password reset clears both counters of failed sign-ins. After 50 failures the account still accepts sign-ins from the clients of its last two sign-ins since the last password reset.

### Response When Limit Exceeded

```json
{
  "success": false,
  "message": "Too many requests. Try again in 42 seconds",
  "code": "rate_limited"
}
```

**HTTP Status:** 429 Too Many Requests. The header `Retry-After` has the seconds to wait.

### Usage Examples

CI runs the `bash` blocks of this page after those of [API.md](API.md), which set `GOSIGN`, `ACCESS_TOKEN` and `API_KEY`.

#### With JWT Token
```bash
curl -sS --fail-with-body -H "Authorization: Bearer $ACCESS_TOKEN" "$GOSIGN/v1/templates"
```

#### With API Key
```bash
curl -sS --fail-with-body -H "X-API-Key: $API_KEY" "$GOSIGN/v1/templates"
```

## Security Best Practices

### API Keys
1. **Store securely** - use secrets manager
2. **Rotation** - regularly create new keys and delete old ones
3. **Expiration** - set expiration dates for automatic rotation
4. **Naming** - use descriptive names for identification
5. **Monitoring** - track `last_used_at` to identify unused keys

### JWT Tokens
1. **HTTPS only** - never transmit over unencrypted connections
2. **Short-lived** - current lifetime is 15 minutes
3. **Access token** - keep it in memory, not in the storage of a browser
4. **Refresh token** - it stays in its `HttpOnly` cookie

## Technical Details

### API Key Generation
- Length: 32 random bytes from crypto/rand
- Format: `gs_live_` and 43 characters of URL-safe base64. Keys made before have 44 characters and no prefix, and work as before
- Storage: SHA256 hash in database, and the last four characters

### Rate Limiter
- Counters are in Redis, shared by all server processes. A window starts with the first request
- Keys start with `rate:`. An email address is in them only as an HMAC
- While Redis is down, requests are not limited, and the server logs an error once a minute

### Authentication Flow

```
Request → Check X-API-Key header
       ├─ Found → Validate → Set principal → Next
       └─ Not found → Check Authorization header
                    ├─ Found → Validate JWT → Read the role from the database → Set principal → Next
                    └─ Not found → 401 Unauthorized
```

The role and the session are read on every request. If the user was removed from the organization of the token, or the session has ended, the answer is 401 with the code `session_revoked`. Refresh the token: a removed member gets one for the personal organization, an ended session gets 401 and has to sign in again.

### What ends a session

| Event | Sessions of the user |
| --- | --- |
| Password reset by the link from the email | All end. The user signs in with the new password |
| Change of the email address, confirmed by the link | All end. The user signs in with the new address |
| Change of the own password | The others end. The current one goes on |
| 2FA turned on (first right code) or off | The others end. The current one goes on |
| 2FA turned off with `reset-2fa` | All end |
| Sign-out, or closing it in the list | That one ends |
| A used refresh token sent again after 30 seconds | That one ends |
| 7 days without a renewal, or 30 days since the sign-in | That one ends |

"End" means at once, for access and refresh tokens.

### Principal and rights

```go
// internal/authz
type Principal struct {
    UserID      string // empty for an API key
    OrgID       string
    Role        Role   // owner, admin, member or viewer; of an API key the role of the key
    ServerAdmin bool
    Kind        Kind   // "user" | "api_key"
}
```

| Right | Viewer | Member | Administrator | Owner | API key |
| --- | --- | --- | --- | --- | --- |
| Read templates, documents, events, counters, the organization and its members. Download finished PDFs | yes | yes | yes | yes | yes |
| Create, change and delete templates and folders. Create, change, send and void documents, remind their signers | no | yes | yes | yes | yes |
| Bulk sends from a CSV file: upload, read, start, cancel, download the result | no | yes | yes | yes | yes |
| See the signing links | no | yes | yes | yes | yes |
| Webhooks, branding, email templates | no | no | yes | yes | yes |
| Export the archive | no | no | yes | yes | yes |
| Change the organization | no | no | yes | yes | no |
| Set the sites that may frame its signing pages | no | no | yes | yes | no |
| Invite, change and remove members and viewers | no | no | yes | yes | no |
| Manage API keys | no | no | yes | yes | no |
| Manage signing keys | no | no | yes | yes | no |
| Invite, change and remove administrators and owners | no | no | no | yes | no |
| Delete the organization, transfer its ownership | no | no | no | yes | no |
| Own profile, password, 2FA, favorites, list of organizations. Create, switch or leave an organization | yes | yes | yes | yes | no |

The column "API key" says what a key can do at all: it also needs a role that has the right. A role that is too low answers 403, an id of another organization 404. A new role works from the next request. The settings under `/v1/server/settings` belong to the server: only its administrators can use them, whatever their role in the organization. A server administrator sees the documents of an organization only as a member of it. An owner cannot be invited, only made from a member. The table is in the code in `internal/authz/policy.go`.

`GET /v1/users/me` lists in `permissions` what the user may do in the current organization, for example `document.write` or `member.manage`. The list of a server administrator also has `server.manage`. The web app shows only what is in the list.

The addresses and answers that changed with organizations are listed in the upgrade notes under [Accounts became organizations](UPGRADE.md#accounts-became-organizations).

### For Developers
- Protect a route with `authz.Require(action)` after `middleware.Protected()`
- Use `authz.From(c)` to get the user and the organization of the request
- Rate limiting is applied automatically to protected routes. Another limit is one `middleware.RateLimit` in `internal/routes/api_routes.go`, or a `middleware.Limit` in a handler if the key is in the body

## Password Management

A new password has 8 characters at least and 72 bytes at most, and cannot be one of the common ones, such as `password` or `12345678`.

### Forgot Password

```http
POST /v1/auth/password/forgot
Content-Type: application/json

{
  "email": "user@example.com"
}
```

**Response:** 200 for any address, registered or not (to prevent email enumeration); 503 if email is not configured on the server

### Reset Password

```http
POST /v1/auth/password/reset
Content-Type: application/json

{
  "token": "reset-token-from-email",
  "new_password": "NewSecureP@ssw0rd123"
}
```

A link works once and ends all sessions of the user. The other unused links of the user stop working too.

### Change the Own Password

```http
POST /v1/users/me/password
Authorization: Bearer <jwt_token>
Content-Type: application/json

{
  "current_password": "SecureP@ssw0rd123",
  "new_password": "NewSecureP@ssw0rd123"
}
```

The current session goes on and the others end. The unused password reset links of the user stop working. A wrong current password answers 400 with the code `current_password_invalid`.

An account that was made by [sign-in through OIDC](#sign-in-through-oidc) has no password. This request answers 400 `password_not_set` for it. The person sets the first password with the link for a forgotten one.

### Change the Email Address

```http
POST /v1/users/me/email
Authorization: Bearer <jwt_token>
Content-Type: application/json

{
  "password": "SecureP@ssw0rd123",
  "new_email": "new@example.com"
}
```

The server emails a link `/auth/change-email#token={token}` to the new address. It works for 24 hours. If another account has the address, the answer is the same but no email goes out. A second request for another address makes the first link useless, and so does a new password.

The address changes when the person opens the link and confirms:

```http
POST /v1/auth/change-email
Content-Type: application/json

{
  "token": "token-from-the-link"
}
```

This needs no login, because the link may be opened in another browser. All sessions of the user end, and the unused password reset links stop working. The old address gets a notice without a link. The errors are 400 `token_invalid`, and 409 `email_taken` if another account has taken the address in the meantime. In both cases nothing changes.

## Error Codes

| Code | Where |
| --- | --- |
| `invalid_credentials` | Sign-in: wrong email or password |
| `invalid_2fa_code` | Second step of a sign-in, 2FA |
| `sign_in_expired` | Second step of a sign-in: the challenge is over. Exchange of a sign-in through OIDC: the code is over |
| `oidc_confirm_expired` | 2FA of an account without a password: the confirmation through the provider is over |
| `oidc_secret_required` | Saving the sign-in provider: its address has changed, and the client secret is missing |
| `oidc_unreachable` | Checking the sign-in provider: `data.error` has what went wrong |
| `password_too_common` | Sign-up, password reset, change of the password |
| `email_not_verified` | Sign-in |
| `email_taken` | Sign-up, confirming a change of the email address |
| `setup_required` | Sign-up on a server without users: [the first user](#first-user) comes with the setup link |
| `registration_closed` | Sign-up without an invitation where [registration is closed](#who-can-register) |
| `email_not_configured` | Sign-up, forgotten password, change of the email address, invitations, sending a document to signers by email, reminders |
| `file_not_ready` | Finished PDF: the worker is making it, somebody still has to sign, or the document was declined, expired or voided. The message tells which |
| `seal_failed` | Finished PDF: the worker has given up. The journal has the [reason](#the-finished-pdf), and `POST /v1/documents/:id/seal` starts the work again |
| `fields_invalid` | Sending: the form or the signers are not complete, or a text of the author has no room in its place. Signing: answers are missing, wrong or too long for their place in the document. `data.fields` has a text by the id of each field |
| `consent_required` | Signing without consent to a known version of the text |
| `name_required` | Signing without a name. The signer gives it with `POST /v1/sign/:token/identify` |
| `not_your_turn` | Other people sign the document first |
| `already_signed` | The signer has signed. The same answers a second time are a success |
| `already_identified` | The sender has given the name and the email address of the signer |
| `not_sent`, `already_sent` | The document is still a draft, or no longer one |
| `completed`, `declined`, `expired`, `voided` | The document has ended this way. For `POST /v1/documents/:id/seal`, `completed` means that the finished PDF is already there |
| `too_soon` | Reminder, status 429: the signer was invited or reminded less than 5 minutes ago |
| `signer_no_email` | Reminder: the signer has no email address, or gets the link from the sender |
| `draft_changed` | Sending or changing a draft: somebody else has changed it at the same moment |
| `already_member` | Invitation of a person who is in the organization |
| `invitation_invalid` | The invitation is unknown, expired, revoked or already used |
| `invitation_email_mismatch` | The invitation is for another address |
| `token_invalid` | Refresh, email verification, change of the email address, password reset, [setup](#first-user) |
| `current_password_invalid` | Change of the password or the email address, 2FA |
| `password_not_set` | Change of the password or the email address, 2FA: the account has no password yet |
| `last_owner` | The last owner leaves the organization, is removed or gets another role |
| `webhook_url_forbidden` | Creating or changing a webhook: the address is not `http` or `https`, has a user name or a password, or leads into the internal network |
| `smtp_auth_insecure` | Saving or testing the email settings: a password without encryption |
| `smtp_password_required` | Saving the email settings: the host or the port has changed, and the password is missing |
| `smtp_failed` | Test email: `data.stage` has the step that failed, `data.error` the answer of the mail server |
| `email_template_invalid` | Replacing the text of an email: it has a mistake. The message names it, with the line if there is one |
| `email_template_protected` | Replacing or restoring an email for signing in: its text cannot be changed |
| `personal_organization` | Deleting a personal organization, or removing or changing the person it belongs to |
| `job_not_dead` | Retry of a job that waits, runs or is done |
| `storage_secret_required` | Checking or saving the storage: the address or the access key has changed, and the secret is missing |
| `tsa_password_required` | Saving the time service: the address or the user name has changed, and the password is missing |
| `signing_key_expired` | Activating a signing key: its certificate has expired |
| `key_file_invalid` | Loading a signing key: the file is not PKCS#12, is damaged, has more than 64 KB or more than 20 certificates, or takes too many iterations for its password |
| `key_password_wrong` | Loading a signing key: the password of the file is wrong |
| `key_missing` | Loading a signing key: the file has no private key for its certificate |
| `logo_invalid` | Uploading a logo: it is not a PNG or JPEG within [the limits](API.md#brand-of-an-organization) |
| `key_too_weak` | Loading a signing key: it is not RSA with 2048 to 8192 bits and not ECDSA P-256, P-384 or P-521 |
| `certificate_expired`, `certificate_not_yet_valid` | Loading a signing key: the certificate is not valid today |
| `certificate_not_for_signing` | Loading a signing key: the certificate is for something else, for example for a website |
| `storage_failed` | Checking the storage: `data.error` has the step and the code of S3 |
| `rate_limited` | Any route, status 429: too many requests. Also status 503 from an upload to a template: four others are waiting, or the wait took longer than 2 minutes. The header `Retry-After` has the seconds to wait |
| `session_revoked` | Any protected route: the session has ended, or the user is no longer in the organization |
| `unauthorized`, `forbidden`, `not_found`, `validation_failed`, `internal` | Any route, by the status of the answer |

## Signing Keys

Every organization seals its finished documents with a key of its own. goSign makes one when the first document needs it: RSA 3072 with a self-signed certificate that is valid for 10 years. Owners and administrators can replace it.

| Request | What it does |
| --- | --- |
| `GET /v1/settings/signing-keys` | Lists the keys, the newest first. `active` marks the one that seals |
| `POST /v1/settings/signing-keys/generate` | Makes a new key |
| `POST /v1/settings/signing-keys/import` | Loads a PKCS#12 file (`.p12` or `.pfx`) |
| `POST /v1/settings/signing-keys/{id}/activate` | Goes back to an older key |
| `GET /v1/settings/signing-keys/{id}/certificate` | Returns the certificate and its issuers in PEM |

This makes a certificate to try with and loads it:

```bash
openssl req -x509 -newkey rsa:2048 -nodes -days 365 -subj "/CN=Acme" -keyout company.key -out company.crt
openssl pkcs12 -export -inkey company.key -in company.crt -out company.p12 -passout pass:secret

curl -sS --fail-with-body "$GOSIGN/v1/settings/signing-keys/import" \
  -H "Authorization: Bearer $ACCESS_TOKEN" \
  -F file=@company.p12 -F password=secret -F name="Company certificate"
```

`name` is only for the list and can be missing. A key that was made or loaded seals from that moment. The older ones stay in the list, because the verification page recognizes the signatures by them. For a loaded key it says that this server signed only when the file is a finished document of this server, since other programs can sign with the same certificate. The password of the file is not stored. No request returns a private key.

goSign replaces its own key after 10 years without asking. It does not do so for a certificate that you have loaded: when that one expires, documents are not sealed until somebody loads or makes another.

### Time Service

`GET` and `PUT /v1/server/settings/tsa` are for the administrator of the server. The time service (RFC 3161) confirms when a document was sealed. Without one the seal has the time of the server.

```json
{"url": "https://tsa.example.com", "username": "acme", "password": "secret"}
```

`PUT` replaces the whole setting. An empty `url` removes the service and its password. `username` and `password` are for a service that needs them. `GET` returns `has_password` in the place of the password. If `password` is missing, the saved one stays, but only for the same address and user name.

## Server Status

`GET /v1/server/status` is for the administrator of the server. `data` has one object for each check, with `status` (`ok`, `warning` or `error`) and, unless it is `ok`, a `code`. `app_url` is `GOSIGN_APP_URL`. The answer has no secrets and no words of other servers; the server log has them.

| Check | What it does | Codes |
| --- | --- | --- |
| `database` | Reads the time of PostgreSQL | `unreachable` |
| `redis` | Pings Redis | `unreachable` |
| `storage` | Writes, reads and deletes a small file in the storage of new files | `unwritable`, `delete_failed` (warning) |
| `worker` | Asks the worker, and looks for jobs that wait too long | `unreachable`, `delayed` (warning), `queue_unreadable` |
| `smtp` | Connects and signs in to the mail server, and sends nothing | `not_configured` (warning), `settings_unreadable`, `unreachable` |
| `signing_key` | Reads the active key of your organization; without one the first document makes it | `expired`, `unreadable` |
| `address` | Looks at `GOSIGN_APP_URL` | `insecure` (warning): plain `http` |
| `clock` | Compares the clocks of the server and of PostgreSQL | `skewed` (warning): more than 5 seconds apart, or `unreachable` |

## Journal of a Document

`GET /v1/documents/:id/events` returns every step of a document in `items`: what happened, when (in UTC), who did it and from which IP address. If a request came with an API key, `actor.key_id` has the id of the key, also after the key was deleted. Rows are only added. The database refuses to change or delete one.

Each event has a SHA-256 hash over its own text and the hash of the event before it. For every request the server calculates the chain again and compares it with the form, the signers, their answers and consents, the finished PDF, and the state of the document. The result is in `chain`:

```json
{"ok": false, "events": 7, "head": "", "broken_at": 6, "reason": "hash"}
```

`broken_at` is the number of the event that does not fit, and `reason` says why. For the two states, and for a PDF that is missing or has no event, `broken_at` is the last event. A chain without a break has `"ok": true` and the last hash in `head`.

| `reason` | Meaning |
| --- | --- |
| `sequence`, `prev_hash` | An event is missing or does not follow the one before it |
| `hash`, `columns` | The event was changed |
| `transition` | The event cannot happen at this point |
| `snapshot` | The form is not the one that was sent |
| `signers` | The signers, their roles or their order are not the ones the document was sent to |
| `values` | The answers are not the ones that were signed |
| `consent` | The consent is not the one that was given |
| `file` | The finished PDF is not the one that was sealed, it is missing after `document.sealed`, or it is there without this event |
| `document_status`, `signer_status` | The state does not follow from the events |

This finds a change that somebody made in the database past goSign. It does not find everything:

- Whoever controls the server can calculate the whole chain again after a change.
- The last events can be cut off without a trace if they changed no state, for example `signer.notified` or `signer.link_issued`.
- The name, email address, IP address, place and times of a signer are not compared with the journal, which has the original ones. The title of the document is not compared with the form that was sent, which has it too.
- The message and the deadline of the sending are in no event, so a change made to them in the database stays unknown. Moving the deadline through goSign adds `document.deadline_changed`.

### The Finished PDF

After the last signature the worker makes the PDF. Everything on its page of signatures comes from the journal and from the form that was sent, so a changed title, name, address, place or time in the tables does not get into it. The page has the number and the hash of `document.completed`. The PDF is sealed with the key of the organization, so the seal covers that hash too, and with it the journal up to this event. Later events are open. For `document.sealed` the server compares the hash in the event with the one of the stored PDF, and a download compares that one with the PDF itself.

Two events follow `document.completed`:

- `document.sealed`: the PDF is there. `data` has its SHA-256 (`sha256`), the `fingerprint` of the certificate and the `level` of the seal: `B-T` with a [time service](#time-service), `B-B` without one.
- `document.seal_failed`: the worker has given up. `data.reason` says why.

| `reason` | Meaning |
| --- | --- |
| `page_changed` | A page is not the one that was sent. The worker does not try again |
| `journal_broken` | The journal does not fit the document. The worker does not try again |
| `signing_key_expired` | The certificate that the organization has loaded has expired. The worker does not try again |
| `too_large` | The PDF would have more than 50 MB or 600 pages, or is too complex to be checked in a minute. The worker does not try again |
| `timestamp_failed` | The time service did not answer, or answered wrong, in all attempts |
| `failed` | Something else, also a worker that was stopped by force during its last attempt. The administrator of the server finds the error in `GET /v1/server/jobs` |

`POST /v1/documents/:id/seal` starts the work again. If the worker is waiting for its next try, it tries now and has all its attempts again. The request answers `202` in both cases, and `sealed` in `GET /v1/documents/:id` becomes `true` when the PDF is there.

## Email Verification

### Verify Email

```http
POST /v1/auth/verify-email
Content-Type: application/json

{
  "token": "token-from-the-link"
}
```

In all links from emails the token comes after `#token=`. A browser does not send this part of an address, so no server or proxy can log it. The page takes the token out of the address bar and sends it in the body of a `POST`. Opening the page uses nothing up, because the person has to press a button. A mail scanner that opens links therefore does no harm.

**Response:**
```json
{
  "success": true,
  "message": "Email verified successfully"
}
```

## Sign-in through OIDC

A server administrator can set up one OpenID Connect provider, see [OIDC.md](OIDC.md). The web app signs in through it with these routes. They are for a browser: a program signs in with a password or uses an API key.

| Route | What it does |
| --- | --- |
| `GET /v1/auth/methods` | `password`: whether everybody may sign in with a password. `oidc.label`: the name of the provider, absent without one. `registration`: true while anybody can register, absent while it takes an invitation |
| `GET /v1/auth/oidc/login` | Sends the browser to the provider and sets the cookie `gosign_oidc`. With `?confirm=1` a signed-in person proves again who they are |
| `GET /v1/auth/oidc/callback` | Where the provider sends the browser back. It redirects to `/auth/callback#code=…` in the web app, or to `/auth/callback#error=…&request=…` |
| `POST /v1/auth/oidc/exchange` | `code` from the fragment. It answers like a sign-in, or with a challenge when two-factor authentication is on |

The way has to end in the browser that started it. It takes at most 10 minutes, the code works once and for one minute. No token is ever in an address. The codes of `error` are `failed`, `email_unverified` and `invitation_required`.

An account without a password sends `confirmation`, the code after `#oidc=` from a way with `confirm=1`, in place of `password` to `/v1/auth/2fa/setup`, `/enable`, `/disable` and `/recovery-codes`. It works for 10 minutes and for one change; after that the answer is 400 `oidc_confirm_expired`. A confirmation is refused when the ID token has no `auth_time`, as with Google: the person then [sets a password](#forgot-password).

When an existing account is linked to the provider for the first time, its owner gets an email. A linked account is not linked by its email address to a second `sub` of the same issuer.

## Sign Out

```http
POST /v1/auth/signout
Cookie: gosign_refresh=eyJhbGc...
```

Closes the session of the cookie and takes the cookie away. It needs no access token, which may have expired already. The access token of the session stops working at once. Without a cookie the answer is 200 and nothing happens.

### Renew and Sign Out with curl

CI runs this block with `GOSIGN`, `EMAIL` and `PASSWORD` of [API.md](API.md). `-c` writes the cookie to a file and `-b` sends it back.

```bash
curl -sS --fail-with-body -c cookies.txt "$GOSIGN/v1/auth/signin" \
  -H "Content-Type: application/json" \
  -d "{\"email\":\"$EMAIL\",\"password\":\"$PASSWORD\"}"

curl -sS --fail-with-body -b cookies.txt -c cookies.txt -X POST "$GOSIGN/v1/auth/refresh"

curl -sS --fail-with-body -b cookies.txt -c cookies.txt -X POST "$GOSIGN/v1/auth/signout"
```

## Roadmap

- [ ] IP whitelist for API keys
- [ ] Audit log for API key usage
- [ ] Dashboard with usage statistics

