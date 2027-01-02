# Sign-in through OIDC

A server administrator can let people sign in through one OpenID Connect provider, such as Keycloak, Google or Microsoft Entra ID. The settings are on the page **Settings, Sign-in with OIDC** (`/settings/oidc`) and work without a restart.

GitHub does not speak OIDC. Put a broker such as Keycloak or Dex between Firmisto and GitHub, and set up the broker here.

- [Before you start](#before-you-start)
- [Connect a provider](#connect-a-provider)
- [Keycloak](#keycloak)
- [Google](#google)
- [Microsoft Entra ID](#microsoft-entra-id)
- [Who gets in](#who-gets-in)
- [Two-factor authentication](#two-factor-authentication)
- [Sign-in with a password](#sign-in-with-a-password)
- [Signing out](#signing-out)
- [When it does not work](#when-it-does-not-work)

## Before you start

- You need to be a server administrator of Firmisto. The first user of the server is one, see [First user and administrators](../README.md#first-user-and-administrators).
- The Firmisto server has to reach the provider by the same address that people open in the browser, and has to trust its certificate. In a container, `localhost` is the container itself.
- `FIRMISTO_APP_URL` has to be the address that people open. Firmisto builds the return address from it, and a sign-in that starts on another host name fails.
- A public provider needs Firmisto on `https`. Google and Entra ID take an `http` return address only for `localhost`.

## Connect a provider

1. In Firmisto, open **Settings, Sign-in with OIDC** and copy the return address shown there. It looks like this:

   ```
   https://sign.example.com/v1/auth/oidc/callback
   ```

2. Create a client at the provider with that return address, as in the sections below. You get an issuer, a client ID and a client secret.
3. Back in Firmisto, enter them in **Provider address (issuer)**, **Client ID** and **Client secret**.
4. Press **Check the connection**. It has to say "The provider answers. The address is right." It reads the description of the provider and does not check the client ID or the secret.
5. Decide who may come in, see [Who gets in](#who-gets-in). To let colleagues without an account in, enter their domain in **Allowed email domains**, turn on **Create new people**, and choose the **Organization** and the **Role**. The list has the organizations that you own or administer, and only its owner can choose the role **Admin**. Later changes of who comes in need an owner or administrator of that organization too.
6. Enter **Name on the button**. People see "Sign in with" and this name.
7. Leave **Sign in with a password** on until the provider works.
8. Press **Save**.
9. Open `/auth/signin` in a private window, press the new button and sign in.

| Field | Meaning |
| --- | --- |
| Provider address (issuer) | The address under which the provider publishes `/.well-known/openid-configuration`. It starts with `https://`; `http://` works for `localhost` only. It must match what the provider calls itself, down to a slash at the end. An empty address turns sign-in through a provider off |
| Client ID and client secret | From the client you create at the provider. The secret is stored encrypted and never shown again. A new provider address asks for the secret again |
| Name on the button | Up to 40 characters |

The client is a confidential one with the authorization code flow. Firmisto sends PKCE (`S256`), asks for the scopes `openid email profile`, and takes the address and the name from the ID token, so the token has to carry `email`.

## Keycloak

The names below are those of the Keycloak 26.8 documentation. Other versions can differ.

To try it on your own computer, start a Keycloak for tests and run Firmisto from source: the server and the web app, both **Backend** and **Frontend** in [Development](../README.md#development). Open Firmisto at `http://localhost:5173`, the `FIRMISTO_APP_URL` of `.env.dev.example`. The pages named below, such as `/auth/signin`, are on that address, and the return address is `http://localhost:5173/v1/auth/oidc/callback`. A Firmisto in the containers of `compose.yaml` cannot reach a Keycloak on your `localhost`.

```
docker run --name firmisto-keycloak -p 127.0.0.1:8180:8080 \
  -e KC_BOOTSTRAP_ADMIN_USERNAME=admin -e KC_BOOTSTRAP_ADMIN_PASSWORD=admin \
  quay.io/keycloak/keycloak:26.8.4 start-dev
```

Open `http://localhost:8180` and sign in as `admin` with the password `admin`. With a Keycloak that you already have, sign in to its admin console.

1. Use a realm of your own, not `master`. To make one: **Manage realms**, **Create realm**, enter `firmisto` as **Realm name**, **Create**.
2. Open **Clients**, **Create client**.
3. Leave **Client type** at OpenID Connect, enter `firmisto` as **Client ID**, **Next**.
4. Turn **Client authentication** on. Leave **Standard flow** checked and uncheck the other flows. **Next**.
5. Put the return address of Firmisto in **Valid redirect URIs**. **Save**.
6. Open the tab **Credentials** of the client and copy **Client secret**.
7. Open **Users**, **Create new user** (or **Add user**). Enter a username, **Email**, **First name** and **Last name**, turn **Email verified** on, **Create**.
8. Open the tab **Credentials** of the user, **Set password**, turn **Temporary** off, and save.

Then [connect it](#connect-a-provider) with these values:

| Field | Value |
| --- | --- |
| Provider address (issuer) | `https://keycloak.example.com/realms/firmisto`, for the test above `http://localhost:8180/realms/firmisto` |
| Client ID | `firmisto` |
| Client secret | from step 6 |

For a first test, allow the domain of the user from step 7 and turn on **Create new people**. When you are done, `docker rm -f firmisto-keycloak` removes the test Keycloak.

## Google

The names below are those of Google's documentation in January 2027. These steps have not been tried with a real Google project.

1. In the [Google Cloud console](https://console.cloud.google.com), choose or create a project and open **Google Auth Platform**.
2. If it says that the platform is not configured yet, press **Get Started**. Enter an app name and a support email, choose the audience and a contact email, accept the policy and press **Create**.
   - **Internal** lets in only the accounts of your Google Workspace organization.
   - **External** lets in any Google account. While its publishing status is Testing, add each person under **Audience, Test users**, or press **Publish app**.
3. Open **Clients**, **Create client**. Choose the application type **Web application**.
4. Under **Authorized redirect URIs**, add the return address of Firmisto. Press **Create**.
5. Copy the client ID and the client secret now. Google shows the whole secret only once. A change of the redirect URIs can take from 5 minutes to a few hours to work.

Then [connect it](#connect-a-provider) with the issuer `https://accounts.google.com`.

Google does not send `auth_time`, the time of the sign-in. A person without a Firmisto password therefore cannot confirm through Google, and [sets a password](#two-factor-authentication) to change two-factor authentication.

## Microsoft Entra ID

The names below are those of Microsoft's documentation in January 2027. These steps have not been tried with a real tenant.

Entra ID sends no `email_verified`, so Firmisto links and creates accounts only with **Trust the provider's email** on. Then whoever can set the email of a person in your directory can enter the Firmisto account with that address, also that of a server administrator. Use a single tenant, and only if your administrators are the ones who set the addresses.

1. Sign in to the [Microsoft Entra admin center](https://entra.microsoft.com) as at least an Application Developer.
2. Open **Entra ID, App registrations, New registration**. Enter a name, choose **Single tenant only** as **Supported account types**, press **Register**.
3. On the **Overview** page, copy **Application (client) ID** and **Directory (tenant) ID**.
4. Under **Manage**, open **Authentication**. On the tab **Redirect URI configuration**, press **Add Redirect URI**, choose **Web**, enter the return address of Firmisto and press **Configure**.
5. Open **Certificates & secrets, Client secrets, New client secret**. Choose how long it lasts, 24 months at most, and press **Add**. Copy the **Value**, not the Secret ID. It is not shown again. Put the end date in your calendar: after it nobody can sign in through Entra ID until you enter a new secret in Firmisto.
6. Open **Token configuration, Add optional claim**, choose the token type **ID**, check `email` and press **Add**. Check `auth_time` too: without it people without a Firmisto password cannot [confirm through Entra ID](#two-factor-authentication). If the portal offers to turn on the Microsoft Graph email permission, accept.
7. Make sure that the people who will sign in have an email address in their profile in Entra ID. Without one the token has no `email` and the sign-in fails.

Then [connect it](#connect-a-provider) with:

| Field | Value |
| --- | --- |
| Provider address (issuer) | `https://login.microsoftonline.com/<Directory (tenant) ID>/v2.0`. Use the ID, not the domain name of the tenant |
| Client ID | Application (client) ID |
| Client secret | the Value from step 5 |

Turn on **Trust the provider's email**.

Entra ID gives every app registration its own `sub` for the same person. If you replace the registration with a new one, Firmisto does not link the existing accounts to it until you [remove their links](#removing-a-link). To renew the secret, add a new one to the same registration.

## Who gets in

A person is known by the issuer and the subject (`sub`) of the ID token. At the first sign-in Firmisto looks for an account with the same email address:

- The account exists and the provider says `email_verified: true`: the two are linked. If nobody had ever confirmed the address of that account, its password is removed and its sessions end.
- The account exists and the provider has not confirmed the address: nothing is linked, and the person is asked to sign in with the password. **Trust the provider's email** links such accounts too. Turn it on only if you give people their addresses yourself, because whoever can set an address at the provider can then enter that account.
- No account: one is created if **Create new people** is on and the domain of the address is in **Allowed email domains**. The person enters the chosen organization with the chosen role. An address that an organization has invited gets an account too, and joins by the link of the invitation. Anybody else is told that they need an invitation.

When an account that already exists is linked for the first time, Firmisto sends its owner an email about it. An account that is linked to one `sub` of an issuer is not linked by its email address to a second one. So somebody who was deleted at the provider and made again does not get in through it, and signs in with a password.

### Removing a link

There is no button for it. On the server, one command removes the link of one account, or with `--all` of every account, and ends all sessions of those people:

```bash
docker compose exec server firmisto unlink-oidc user@example.com
docker compose exec server firmisto unlink-oidc --all
```

With Firmisto run from source, use your build of the server in the folder of the repository:

```bash
set -a; . ./.env; set +a
./bin/firmisto unlink-oidc user@example.com
```

The next sign-in through the provider links the account by its email address again, under the rules above. Use it after you have replaced the app registration or moved the people to new accounts at the provider, and when somebody was linked who should not be. Until they are linked again, people without a Firmisto password cannot sign in if the provider is gone; they set a password with "Forgot password".

An account that a sign-in through the provider has created has no password. Its owner can set one with "Forgot password".

Blocking or deleting somebody at the provider stops new sign-ins through it. It does not end the sessions that are open, which can last up to 30 days, and does not remove a Firmisto password. Remove the person from the organization in Firmisto too.

## Two-factor authentication

Firmisto asks for its own code after the provider too, if the person has turned it on.

Each person turns it on under **Settings, Sign-in and security** (`/settings/security`), in **Code at sign-in**:

1. An account without a password presses **Confirm with** and the name of the provider, and signs in there. An account with a password types it into **Current password**.
2. Press **Set up**, scan the QR code with an authenticator app, type the code that the app shows and press **Turn on**.
3. Save the recovery codes. They are shown once.

An account without a password confirms through the provider again for every later change, such as turning the code off. Firmisto accepts the confirmation only if the ID token says when the person signed in (`auth_time`) and that was just now:

| Provider | `auth_time` |
| --- | --- |
| Keycloak | Sent by default |
| Entra ID | Only with the optional claim |
| Google | Not sent |

Without it the person sets a password with "Forgot password", which sends a link by email, and uses the password in place of the confirmation. The server needs [email](../README.md#email) for that.

For a lost phone, see [Lost phone](../README.md#lost-phone).

## Sign-in with a password

Turning **Sign in with a password** off leaves passwords to server administrators, so that a broken provider does not lock everybody out. Others get the same answer as for a wrong password. The administrator who turns it off needs a password of their own. Sessions that are open stay. A person who registers with a password afterwards, with an invitation or where [registration is open](API_AUTHENTICATION.md#who-can-register), cannot sign in with it.

Without a provider (an empty issuer) passwords work for everybody.

## Signing out

**Sign out of the account** ends the session in Firmisto only. The session at the provider stays open, so the button of the provider lets the same person back in without a password. On a shared computer, sign out at the provider too, or work in a private window and close all private windows afterwards. The same applies when you test a second account.

## When it does not work

Every sign-in that the provider or Firmisto refuses leaves a line `Sign-in with the provider failed` in the server log, with a request number and the reason. The page "That did not work" and a refused confirmation on the security page show that number. "An account with this email already exists" and "You need an invitation" show none: find their line by its time.

```
docker compose logs server | grep "Sign-in with the provider failed"
```

With Firmisto run from source, the log is what the server prints in its terminal.

In the table, a row that starts with "In the log" names a reason from that line. On the screen those failures read "Could not sign in through … Try again." with the request number.

| What you see, or find in the log | Cause and what to do |
| --- | --- |
| The provider shows its own error about the redirect URI | The return address at the provider differs from the one on the settings page, in the scheme, host, port or path |
| **Check the connection** fails | The issuer is wrong, the server cannot reach it or does not trust its certificate. The answer under the button says which |
| In the log: `oidc: exchange the code` | Usually a wrong or expired client secret |
| In the log: `oidc: check the ID token` | The clock of the server is off, or the provider names itself differently |
| In the log: `the ID token has no email` | The person has no email at the provider, or Entra ID lacks the optional claim |
| "An account with this email already exists" | The provider has not confirmed the address. In Keycloak, turn **Email verified** on. For Entra ID, see **Trust the provider's email** |
| In the log: `the provider has not confirmed the address of a new person` | The same, for somebody without an account |
| On the security page: "The sign-in provider does not say when you signed in" | The ID token has no `auth_time`, see [Two-factor authentication](#two-factor-authentication) |
| "You need an invitation" | The domain is not in **Allowed email domains**, or **Create new people** is off |
| In the log: `the state is unknown, used, expired or of another browser` | The sign-in took more than 10 minutes, was finished in another browser, or started on a host name other than the one in `FIRMISTO_APP_URL` |

If the provider is down and password sign-in is off, a server administrator presses **Server administrator sign-in** on the sign-in page.
