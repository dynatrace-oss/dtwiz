# Design: OAuth Login

## Context

dtwiz reads credentials in `getDtEnvironment` (`cmd/auth.go`): the environment URL from `--environment` or `DT_ENVIRONMENT`, and a platform token from `--platform-token` or `DT_PLATFORM_TOKEN`. If either is missing, the command fails with a `ConfigError`.

Most users get that token from the QuickStart app on their tenant. QuickStart creates a dedicated service user for the person, binds the **DtWiz Ingestion User** policy to it (provisioned by default on customer tenants), and creates a platform token on the service user's behalf with dtwiz's combined scope list. It stores one token per user and regenerates it when the scope list changes.

dtwiz already depends on the dtctl SDK (`github.com/Dynatrace/dtctl/sdk` v0.45.0) for `auth`, `httpclient`, `urls`, `settings`, `extension` and `query`. The SDK's `session` package has what a login needs:

- `OAuthFlow.Start`: browser authorization-code flow with PKCE and a local callback server.
- `TokenManager`: stores tokens in the OS keyring (or a file, with `DTCTL_TOKEN_STORAGE=file`) and refreshes them.
- `OAuthFlow.RefreshToken`: exchanges a refresh token for a new access token.
- `OAuthConfigFromEnvironmentURL`: the SSO endpoints for the environment's stage (prod, dev or sprint). The caller can set its own `ClientID`.
- `Config`, `LoadFrom`, `GetContext`: dtctl's config and contexts.

The SDK leaves scope selection to the caller: `OAuthConfig.Scopes` is what the login flow requests. The scopes a client may be granted are fixed when the client is registered.

## Goals / Non-Goals

**Goals:**

- A browser login that removes the need to create and export a platform token by hand.
- No change for users who set `DT_PLATFORM_TOKEN` or `--platform-token`.
- dtctl not required, and dtctl's config and sessions never changed.
- The same kind of token QuickStart gives users today, so installs, written configs and permissions behave the same.

**Non-Goals:**

- Remote installs. They build on this later, in their own change.
- Headless login (device code flow). Headless and CI keep using environment variables.
- A context switcher. dtwiz keeps one session per environment and takes the environment from `--environment` or `DT_ENVIRONMENT`, as it does today.
- One login shared with dtctl. Users of both tools log in to each; with an SSO session already in the browser, the second login is a quick redirect.
- Minimal scopes per install method. dtwiz keeps its one combined scope list; splitting it is separate work.
- Classic access tokens. The existing `--access-token` behaviour is unchanged.

## Decisions

### dtwiz's own OAuth client and config

dtwiz logs in with its own OAuth clients, `dt0s12.dtwiz-prod`, `dt0s12.dtwiz-dev` and `dt0s12.dtwiz-sprint`, chosen from the environment URL with the SDK's stage detection. It keeps its sessions in its own config. **It never writes dtctl's config, and users don't need dtctl installed.**

dtctl's maintainers reviewed the first version of this design, which reused dtctl's clients and wrote dtctl's config, and recommended this instead (2026-12-04). Reusing dtctl's client is fine for a tool that only reads dtctl's config, as `dtui` does. dtwiz would have written dtctl's config and put IAM-write scopes into dtctl's contexts, including read-only ones. Its own client is also the better experience:

- Most dtwiz users don't have dtctl, so for them it is one `dtwiz auth login` either way.
- The consent screen says "dtwiz" and lists six scopes, instead of about a hundred under "dtctl".
- dtwiz owns its scope list and can change it without touching dtctl's registrations.

`DTWIZ_OAUTH_CLIENT_ID` overrides the client ID, for testing a registration before dtwiz ships with it.

#### Storage

- **Auth config:** `<user config dir>/dtwiz/auth.json` (`os.UserConfigDir`), mode 0600. One entry per environment: the URL, the requested and granted scopes, the login time and where the token is stored. It holds no secret.
- **Refresh token:** in the OS keyring, service `dtwiz`, keyed by the environment host. With `DTWIZ_TOKEN_STORAGE=file`, in `<user config dir>/dtwiz/tokens/<host>`, mode 0600, for containers, CI runners and sandboxed shells without a keyring. If the keyring fails, the error names `DTWIZ_TOKEN_STORAGE=file`.
- The session stores only the refresh token. Provisioning exchanges it for an access token (`OAuthFlow.RefreshToken`) when it needs one. That keeps the keyring entry small enough for Windows Credential Manager. The platform token provisioning creates is stored the same way, under its own key.

#### Environment

`auth login` takes the environment from `--environment` or `DT_ENVIRONMENT`. It keeps only the URL's origin, so a URL copied from the browser with an app path works. Without either, it uses the environment of dtctl's current context, if dtctl is set up, and says so. It only reads dtctl's config, honoring `DTCTL_CONFIG` and never a `.dtctl.yaml` in the working directory.

#### Re-running login

Login is idempotent. A stored session for the environment is reused without opening the browser when it requested every scope in dtwiz's current list, its refresh token is still in storage, and SSO still accepts it. SSO's refresh tokens are opaque, so dtwiz can't read an expiry from them; it checks the session by exchanging the refresh token for an access token, and stores the new refresh token if SSO returns one. Otherwise login opens the browser and replaces the session. So a release that adds a scope prompts one new login, and nothing else does.

### The session provisions a token; it is not the credential

The OAuth access token is not used for dtwiz's API calls. After login, dtwiz uses it once to provision a dtwiz platform token, the same way QuickStart does:

1. Create a service user for the person (`iam:service-users:create`), named `dtwiz-service-user (<email>)` and tagged `dtwiz`, or use the one dtwiz created earlier. The tenant API can't list service users, so dtwiz stores the service user's UUID and group in its auth config.
2. Bind the DtWiz Ingestion User policy to it (`iam:bindings:write`). A "binding already exists" answer counts as success, as in QuickStart.
3. Create a platform token on the service user's behalf (`platform-token:tokens:write`, `iam:service-users:use`) with dtwiz's combined scope list, the one in the README. That list is identical to QuickStart's `PLATFORM_TOKEN_SCOPES`.
4. Store the token next to the refresh token: in the OS keyring, service `dtwiz`, key `<host>.platform-token`, or with `DTWIZ_TOKEN_STORAGE=file` in `<user config dir>/dtwiz/tokens/<host>.platform-token`.

Later runs reuse the stored token, so there's one token per user and environment instead of one per install. dtwiz records a scope-list version next to it, like QuickStart's `CURRENT_PLATFORM_TOKEN_VERSION`. When dtwiz's scope list grows, it creates a new token, provided the session is still valid. If the session has expired, it asks the user to run `dtwiz auth login`.

This answers three review points at once:

- **Scopes.** The OAuth session only needs the four provisioning scopes, not the 46 scopes dtwiz's API calls need. The ingest scopes are on the platform token, and the policy governs them.
- **Installed configs.** The OTel collector config, Kubernetes secrets and CloudFormation parameters get a normal platform token, exactly as with a pasted one. No install-time token creation and no per-method scope split.
- **Permissions.** A service user backed by a dedicated policy is the model dtwiz users already have through QuickStart. The token keeps working after the person leaves, and it carries only what the policy allows, not the person's own permissions.

Alternative considered: a platform token owned by the logged-in user. It needs no new client scopes, because the dtctl client already has `platform-token:tokens:write`. Rejected because the token carries the person's own permissions and dies with their account, which is not how QuickStart tokens behave.

Alternative considered: the OAuth access token as the credential, with a platform token created per install for written configs (this proposal's first draft). Rejected because the dtctl client would need 30 more scopes, and per-install scoped tokens need a scope split dtwiz doesn't have.

### Scopes on dtwiz's OAuth client

The login requests `openid`, `offline_access`, `iam:service-users:create`, `iam:service-users:use`, `iam:bindings:write` and `platform-token:tokens:write`, and dtwiz's clients are registered with exactly those. SSO rejects the whole authorize request ("Invalid oAuth2 request") if it names a scope the client doesn't allow, so the request and the registration have to match. A login against dtctl's client on 2026-12-03 showed this.

SSO also drops scopes the user's own permissions don't allow, without failing the login. dtwiz compares the granted scopes with its list after login and in `auth status`, and names any that are missing, so the user knows which permission to ask for before provisioning fails with a 403.

### Credential order: flag, then env var, then provisioned token

`getDtEnvironment` keeps its current order and adds the provisioned token last:

1. `--platform-token`
2. `DT_PLATFORM_TOKEN`
3. With the flag on: the dtwiz platform token stored for the environment. If no environment is given, dtctl's current context supplies it (read only). If no token is stored but a dtwiz session exists, dtwiz provisions one first.

A token set by flag or env var always wins, so CI and existing scripts behave exactly as before. The provisioned token is a platform token, so `newCredentialClient` and every downstream call work unchanged.

### Tenant API for provisioning

QuickStart calls the IAM endpoints through `@dynatrace-sdk/client-iam-reserved-v2` (`/platform-reserved/iam/v2/...`). The dtctl SDK's `api/platformtoken` uses the account API (`/iam/v1/accounts/{uuid}/platform-tokens`), which needs the account UUID and an account login. **Task 1.2 result (2026-11-27):** the account API is not a usable fallback. The account login didn't grant the `platform-token:tokens:*` scopes, because SSO drops scopes the user's permissions don't allow, and the account API refused both the policy binding and the token creation; only creating the service user worked. dtwiz therefore uses the tenant endpoints, as QuickStart does, with its own client (task 1.1). **Task 1.2 result (2026-12-07):** on a dev tenant, a dtwiz-client access token with the provisioning scopes created a service user (`POST /platform-reserved/iam/v2/service-users`, which returns the service user's `uuid` and `groupUuid`), bound the DtWiz Ingestion User policy (`POST .../bindings/{policyUuid}` with `{"groups":[groupUuid]}`, 204; a second bind returns 400 "such binding already exists") and created a platform token (`POST .../platform-token` with `scope`, `userUuid`, `name` and `tags`). The token worked for settings and DQL. Every call needs the user to hold `iam:service-users:create`, `iam:service-users:use` and `iam:bindings:write` from an account policy; without them the calls return 403 "Permission denied", even for a tenant admin.

### Feature flag `oauth-login`

Registered like the other flags: global on root, off by default, described as "enable dtwiz auth login and the OAuth credential source (experimental)". While it's off:

- `auth` is hidden from help, and running it returns the experimental-feature error naming `--oauth-login` / `DTWIZ_OAUTH_LOGIN`.
- `getDtEnvironment` never reads dtctl's config or the keyring.
- `status` output is unchanged.

### Logout

`dtwiz auth logout` removes dtwiz's session for the environment (its refresh token and its auth-config entry) and the stored dtwiz platform token. Without an environment it removes the only session, and asks for `--environment` when there are several. dtctl's logins are never touched. It doesn't revoke the platform token or delete the service user, because installed collectors and secrets use the token. The command says so and points to the UI page where it can be revoked.

### Status

`dtwiz auth status` lists the environments dtwiz is logged in to, when each login happened, and any scopes the login wasn't granted. It doesn't call SSO, so it can't tell whether a session still works; `dtwiz auth login` checks that.

`dtwiz status` adds a "Credentials" line: `--platform-token`, `DT_PLATFORM_TOKEN`, or `dtwiz login (service user <name>, token expires …)`. Neither prints a token.

## Risks / Trade-offs

- **Client registrations.** dtwiz's three OAuth clients are registered (live since 2026-12-07). A scope added to dtwiz's list has to be added to the registrations first, or SSO rejects the login. `DTWIZ_OAUTH_CLIENT_ID` points a test build at a registration under review.
- **Two logins for users of both tools.** dtwiz and dtctl don't share a session. With an SSO session in the browser, the second login is a redirect, not a password prompt.
- **Reserved tenant API.** QuickStart uses `platform-reserved` endpoints. Task 1.2 showed a CLI client can call them, but they are not a published API and could change.
- **Provisioning needs IAM rights.** Creating service users and bindings requires permissions not every user has, and SSO silently drops the scopes the user isn't permitted. dtwiz names the missing scopes after login and, when provisioning gets a 403, falls back to asking for a QuickStart token. A permission check before provisioning moved to the `oauth-permission-check` change.
- **Sandboxed shells can't read the macOS keychain.** This already happens with dtctl inside AI-agent sandboxes. `DTWIZ_TOKEN_STORAGE=file` works around it, and the keyring error points to it.
- **Policy UUID per stage.** QuickStart hard-codes the DtWiz Ingestion User policy UUID for dev, sprint and prod. dtwiz uses the same three fixed values; no lookup is needed.

## Migration Plan

None. With the flag off, nothing changes. GA is a later PR that deletes the flag.
