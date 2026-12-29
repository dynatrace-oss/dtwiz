# Tasks

## 1. Prerequisites

- [x] 1.1 Register dtwiz's OAuth clients `dt0s12.dtwiz-prod`, `-dev` and `-sprint` (authorization code with PKCE, redirect `http://localhost:3232/auth/login`) with `openid`, `offline_access`, `iam:service-users:create`, `iam:service-users:use`, `iam:bindings:write` and `platform-token:tokens:write`, and get it approved. dtctl's maintainers recommended a dtwiz client over adding these scopes to dtctl's clients (2026-12-04). Approved and live on all three stages on 2026-12-07.
- [x] 1.2 On a sprint tenant, with a dtwiz-client token that has the provisioning scopes, create a service user, bind the DtWiz Ingestion User policy and create a platform token through the tenant endpoints QuickStart uses (`/platform-reserved/iam/v2/...`). Record the result in `design.md` before task 6. (The account API was ruled out on 2026-11-27.) Done on a dev tenant on 2026-12-07; the result is in `design.md`.

## 2. Feature flag

- [x] 2.1 Register `OAuthLogin` in `pkg/featureflags/featureflags.go` (`oauth-login`, `DTWIZ_OAUTH_LOGIN`, default `false`, description ending "(experimental)"). Verify with new cases in `pkg/featureflags/featureflags_test.go`: default off, env `true`/`1` on, and the flag appears in `List()`.

## 3. Login and logout

- [x] 3.1 Add a self-contained package that wraps `session.OAuthFlow` with dtwiz's client for login, session lookup and logout, keeps sessions in dtwiz's auth config with the refresh token in the OS keyring (or a file with `DTWIZ_TOKEN_STORAGE=file`), reuses a valid session, and reads dtctl's current context only to suggest the environment. Verify with unit tests that stub the browser login, use a temp `HOME` and an in-memory keyring, and check that dtctl's config is never written.
- [x] 3.2 Add `dtwiz auth login`, `dtwiz auth logout` and `dtwiz auth status`, hidden unless the flag is on, returning the experimental-feature error when it's off. Login and status name scopes the login wasn't granted. Verify with `cmd` tests for help output and the flag-off error, with no network call.
- [x] 3.3 Log in for real on prod and sprint, and confirm the granted scopes, that a second login reuses the session, and that logout removes it. Done on 2026-12-07: all six scopes granted on prod. The refresh token is opaque, so reuse is checked with a token refresh, not an expiry.

## 4. Credential source

- [x] 4.1 Add the provisioned dtwiz token as the third source in `getDtEnvironment`, only when the flag is on, including the environment from dtctl's current context and the missing-scope check. Verify with `cmd/credentials_test.go` cases for each scenario in the spec's "Credential source order" requirement.

## 5. Status

- [x] 5.1 Show the credential source in `dtwiz status` when the flag is on. Verify with `cmd/credentials_test.go` cases asserting the line and that no token text appears.

## 6. Service-user token

- [x] 6.1 Provision the dtwiz token: create or find the service user, bind the DtWiz Ingestion User policy (treating "binding already exists" as success), create the platform token with the README scope list and a scope-list version, and store it in the keyring with the SDK's file fallback. When the tenant refuses with 403, name the missing permissions and point to a QuickStart token through `--platform-token` or `DT_PLATFORM_TOKEN`. Verify with tests against a fake IAM API for each scenario in the spec's "Service-user platform token" requirement. Checking permissions before provisioning moved to the `oauth-permission-check` change, because it waits on a platform API.

## 7. Integration check

- [ ] 7.1 Run `make test` and `make lint`. On a snapshot build with `DTWIZ_OAUTH_LOGIN=true`, run `dtwiz auth login`, `dtwiz status`, a dry-run install, then `dtwiz auth logout`, on macOS and Linux. Confirm dtctl's config is unchanged, the service user and token appear in the UI, and a second install reuses the token.
- [x] 7.2 Document `auth`, the flag and the credential order in `README.md`, and add an `[Unreleased]` CHANGELOG entry.

## Workflow follow-up

- [ ] Archive the OpenSpec change in the last implementation PR.
