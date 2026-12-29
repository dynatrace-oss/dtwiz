# Spec Delta

## Purpose

Define how dtwiz checks the logged-in user's IAM permissions before it creates its service user and platform token.

## ADDED Requirements

### Requirement: Permission check before provisioning

When the `oauth-login` feature flag is enabled and dtwiz needs to create its platform token, dtwiz SHALL check that the logged-in user has `iam:service-users:create`, `iam:service-users:use` and `iam:bindings:write` for the environment before it calls the IAM API, and SHALL NOT create a service user, binding or token when one is missing.

#### Scenario: Permissions present

- **GIVEN** the user is logged in and has all provisioning permissions
- **WHEN** the user runs a dtwiz command that needs the tenant and no dtwiz token is stored
- **THEN** dtwiz creates its service user and platform token

#### Scenario: Permission missing

- **GIVEN** the user is logged in and lacks `iam:bindings:write`
- **WHEN** the user runs a dtwiz command that needs the tenant and no dtwiz token is stored
- **THEN** no service user, binding or token is created
- **AND** dtwiz names the missing permission and asks for a platform token through `--platform-token` or `DT_PLATFORM_TOKEN`

#### Scenario: Check unavailable

- **GIVEN** the permission check fails because the tenant doesn't offer it or is unreachable
- **WHEN** dtwiz needs to create its platform token
- **THEN** dtwiz tries to provision as before, and a 403 from the IAM API gives the same message as a missing permission

### Requirement: Login and status report missing permissions

When the `oauth-login` feature flag is enabled, `dtwiz auth login` and `dtwiz auth status` SHALL name any provisioning permission the user lacks for the environment, alongside any scope the login wasn't granted.

#### Scenario: Status names a missing permission

- **GIVEN** the user is logged in and lacks `iam:service-users:create`
- **WHEN** the user runs `dtwiz auth status`
- **THEN** the output names `iam:service-users:create` and contains no token
