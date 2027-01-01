# Sign-in through OIDC

A server administrator can let people sign in through one OpenID Connect provider, such as Keycloak, Google or Microsoft Entra ID. The settings are on the page **Settings, Sign-in with OIDC** (`/settings/oidc`) and work without a restart.

GitHub does not speak OIDC. Put a broker such as Keycloak or Dex between goSign and GitHub, and set up the broker here.

## What to enter

| Field | Meaning |
| --- | --- |
| Provider address (issuer) | The address under which the provider publishes `/.well-known/openid-configuration`. It starts with `https://`; `http://` works for `localhost` only. It must match what the provider calls itself, down to a slash at the end |
| Client ID and client secret | From the client you create at the provider. The secret is stored encrypted and never shown again. A new provider address asks for the secret again |
| Name on the button | People see "Sign in with" and this name |

At the provider, register this return address (the page shows it too):

```
https://sign.example.com/v1/auth/oidc/callback
```

The client is a confidential one with the authorization code flow. goSign sends PKCE (`S256`), asks for the scopes `openid email profile`, and takes the address and the name from the ID token, so the token has to carry `email`.

"Check the connection" reads the description of the provider at the issuer. It does not check the client ID or the secret: sign in once to check those.

## Who gets in

A person is known by the issuer and the subject (`sub`) of the ID token. At the first sign-in goSign looks for an account with the same email address:

- The account exists and the provider says `email_verified: true`: the two are linked. If nobody had ever confirmed the address of that account, its password is removed and its sessions end.
- The account exists and the provider has not confirmed the address: nothing is linked, and the person is asked to sign in with the password. "Trust the provider's email" links such accounts too. Turn it on only if you give people their addresses yourself, because whoever can set an address at the provider can then enter that account.
- No account: one is created if "Create new people" is on and the domain of the address is in "Allowed email domains". The person enters the chosen organization with the chosen role. An address that an organization has invited gets an account too, and joins by the link of the invitation. Anybody else is told that they need an invitation.

An account made this way has no password. Its owner can set one with "Forgot password".

Two-factor authentication of goSign is asked after the provider too. An account without a password confirms through the provider again, where it would type the password, to change it.

## Sign-in with a password

Turning "Sign in with a password" off leaves passwords to server administrators, so that a broken provider does not lock everybody out. Others get the same answer as for a wrong password. The administrator who turns it off needs a password of their own. Sessions that are open stay.

Without a provider (an empty issuer) passwords work for everybody.

## Keycloak

1. In your realm, create a client: type OpenID Connect, client ID `gosign`, "Client authentication" on, only "Standard flow".
2. Valid redirect URIs: the return address above.
3. Copy the secret from the tab "Credentials".
4. The issuer is `https://keycloak.example.com/realms/<realm>`.
5. Users need an email address with "Email verified" on.

## Google

1. In the Google Cloud console, under "APIs & Services, Credentials", create an OAuth client of the type "Web application".
2. Add the return address to "Authorized redirect URIs".
3. The issuer is `https://accounts.google.com`.

Google does not make a signed-in person type their password again when they confirm a change of two-factor authentication. The code of goSign is still asked.

## Microsoft Entra ID

1. Register an application for your tenant only, with a Web redirect URI set to the return address, and create a client secret.
2. Under "Token configuration", add the optional claim `email` to the ID token.
3. The issuer is `https://login.microsoftonline.com/<tenant-id>/v2.0`.

Entra ID sends no `email_verified`, so linking and creating accounts need "Trust the provider's email". Only use it with a single tenant whose addresses your administrators set.

## When it does not work

The page of a failed sign-in shows a request number. The server log has a line `Sign-in with the provider failed` with that number and the reason: a wrong secret, a clock that is off, a token without an email, a state older than 10 minutes.

A sign-in has to start and end in the same browser. A link copied to another browser is refused.
