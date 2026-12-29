# Proposal: OAuth Permission Check

## Why

With `oauth-login`, dtwiz creates its own platform token on a service user. The user's own IAM permissions decide whether that works: they need `iam:service-users:create`, `iam:service-users:use` and `iam:bindings:write`. Today dtwiz names scopes SSO didn't grant after login, and otherwise finds out only when the tenant answers 403 to one of the IAM calls. By then it may already have created a service user that it can't bind the DtWiz Ingestion User policy to.

The tenant offers no way yet for dtwiz to check a user's effective IAM permissions before calling the IAM API. That is why this was split out of `oauth-login`: everything else there has shipped, and this check waits on a platform API.

## What Changes

- Before it creates anything, dtwiz checks that the logged-in user has the provisioning permissions for the environment.
- When one is missing, dtwiz creates nothing, names the missing permissions, and asks for a platform token from the QuickStart app through `--platform-token` or `DT_PLATFORM_TOKEN`, as it does today after a 403.
- `dtwiz auth login` and `dtwiz auth status` report missing permissions, not only missing scopes.
- If the check itself can't run, for example on a tenant without the API, dtwiz behaves as it does today: it tries to provision and handles a 403.
- Everything stays behind the `oauth-login` feature flag.

## Capabilities

### New Capabilities

- `oauth-permission-check`: Check the user's provisioning permissions before dtwiz creates its service user and platform token.

### Modified Capabilities

## Impact

- `pkg/oauth`: a permission check before the first IAM write.
- `cmd/auth_login.go`, `cmd/auth_status.go`: report missing permissions.
- `cmd/credentials.go`: the existing "provisioning not allowed" message is reused.
- Depends on a platform API for checking a user's effective permissions. No work starts until it is available.
- Rollback: turn the `oauth-login` flag off.
