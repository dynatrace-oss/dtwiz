# Spec Delta

## Purpose

Define how dtwiz logs in to a Dynatrace environment through the browser, uses that session to provision a platform token on a dedicated service user, and uses that token as a credential source.

## ADDED Requirements

### Requirement: Browser login with dtwiz's own client

When the `oauth-login` feature flag is enabled, `dtwiz auth login` SHALL run the OAuth authorization-code flow with PKCE for the given environment, using dtwiz's OAuth client for the environment's SSO stage, and SHALL store the session in dtwiz's own config with the refresh token in the OS keyring. dtwiz SHALL NOT write dtctl's config or token storage, and SHALL NOT require dtctl.

#### Scenario: Login stores a dtwiz session

- **GIVEN** the `oauth-login` feature flag is enabled
- **WHEN** the user runs `dtwiz auth login --environment https://abc12345.apps.dynatrace.com` and completes the browser login
- **THEN** dtwiz's auth config lists the environment, with no secret in it
- **AND** the refresh token is in the OS keyring under the service `dtwiz`
- **AND** dtctl's config is unchanged

#### Scenario: Login without a keyring

- **GIVEN** the `oauth-login` feature flag is enabled and `DTWIZ_TOKEN_STORAGE=file`
- **WHEN** the user logs in
- **THEN** the refresh token is written to a file only the user can read, and not to the keyring

#### Scenario: Environment from dtctl

- **GIVEN** the `oauth-login` feature flag is enabled, neither `--environment` nor `DT_ENVIRONMENT` is set, and dtctl's current context points to an environment
- **WHEN** the user runs `dtwiz auth login`
- **THEN** dtwiz logs in to that environment and says where it came from
- **AND** dtctl's config is not modified

#### Scenario: Login again reuses the session

- **GIVEN** a dtwiz session for the environment that requested every current scope, and whose stored refresh token SSO still accepts
- **WHEN** the user runs `dtwiz auth login` again
- **THEN** dtwiz reports the existing login and doesn't open the browser
- **AND** if SSO returned a new refresh token, dtwiz stores it

#### Scenario: Session no longer accepted

- **GIVEN** a dtwiz session whose refresh token SSO rejects, for example because it expired
- **WHEN** the user runs `dtwiz auth login`
- **THEN** dtwiz opens the browser and replaces the session

#### Scenario: Scope list changed

- **GIVEN** a dtwiz session that didn't request a scope in dtwiz's current list
- **WHEN** the user runs `dtwiz auth login`
- **THEN** dtwiz opens the browser and replaces the session

#### Scenario: Scope not granted

- **GIVEN** the user's permissions don't allow one of dtwiz's scopes
- **WHEN** the user completes the browser login
- **THEN** the login succeeds, and dtwiz names the scopes that weren't granted

### Requirement: Credential source order

dtwiz SHALL resolve the platform credential in this order: `--platform-token`, then `DT_PLATFORM_TOKEN`, then, only when the `oauth-login` feature flag is enabled, the dtwiz platform token provisioned for the environment.

#### Scenario: Env var wins over a session

- **GIVEN** the `oauth-login` feature flag is enabled, `DT_PLATFORM_TOKEN` is set, and a dtwiz token is stored
- **WHEN** the user runs a dtwiz command
- **THEN** dtwiz uses `DT_PLATFORM_TOKEN`

#### Scenario: Flag off ignores sessions

- **GIVEN** the `oauth-login` feature flag is disabled, no platform token is set, and an OAuth session and a stored dtwiz token exist
- **WHEN** the user runs a dtwiz command that needs the tenant
- **THEN** dtwiz fails with the existing "no Dynatrace platform token configured" error
- **AND** neither dtwiz's auth config, dtctl's config nor the keyring is read

#### Scenario: Environment from dtctl's current context

- **GIVEN** the `oauth-login` feature flag is enabled, neither `--environment` nor `DT_ENVIRONMENT` is set, and dtctl's current context points to an environment dtwiz has a session for
- **WHEN** the user runs a dtwiz command
- **THEN** dtwiz uses that environment and the dtwiz token for it

### Requirement: Service-user platform token

When the `oauth-login` feature flag is enabled and dtwiz has an OAuth session but no stored token for the environment, dtwiz SHALL create a service user, bind the DtWiz Ingestion User policy to it, create a platform token on its behalf with dtwiz's combined scope list, and store that token in the OS keyring. dtwiz SHALL use that token, never the OAuth access token, for API calls and for every config it writes.

#### Scenario: First use provisions a token

- **GIVEN** the `oauth-login` feature flag is enabled, the user is logged in, and no dtwiz token is stored for the environment
- **WHEN** the user runs a dtwiz command that needs the tenant
- **THEN** dtwiz creates the service user, the policy binding and the platform token, and stores the token
- **AND** the command runs with that token

#### Scenario: Stored token is reused

- **GIVEN** a dtwiz token is stored for the environment and its scope-list version is current
- **WHEN** the user runs several installs
- **THEN** no new service user or platform token is created
- **AND** every written config contains the stored token

#### Scenario: Scope list changed

- **GIVEN** the stored token's scope-list version is older than dtwiz's and the session is valid
- **WHEN** the user runs a dtwiz command that needs the tenant
- **THEN** dtwiz creates a new token on the same service user and replaces the stored one

#### Scenario: Stored token rejected

- **GIVEN** a dtwiz token is stored for the environment and the session is valid
- **AND** the tenant rejects the token, for example because an admin deleted its service user
- **WHEN** the user runs a dtwiz command that needs the tenant
- **THEN** dtwiz prints that the tenant rejected the token, drops it and creates a new one, on a new service user if the old one is gone

#### Scenario: Recent token rejected

- **GIVEN** a dtwiz token was created less than five minutes ago
- **AND** the tenant rejects it
- **WHEN** the user runs a dtwiz command that needs the tenant
- **THEN** dtwiz keeps the token, does not create another, and warns that the tenant rejected it

#### Scenario: New token not yet accepted

- **GIVEN** dtwiz just created a token and the tenant still rejects it
- **WHEN** the user runs a dtwiz command that needs the tenant
- **THEN** dtwiz prints that it is waiting for the tenant to accept the token, and gives up after 30 seconds

#### Scenario: Binding already exists

- **GIVEN** the DtWiz Ingestion User policy is already bound to the service user
- **WHEN** dtwiz provisions a token
- **THEN** the "binding already exists" response counts as success

#### Scenario: Provisioning not allowed

- **GIVEN** the user lacks the permission to create service users, bindings or platform tokens
- **WHEN** dtwiz tries to provision a token
- **THEN** dtwiz names the missing permissions and asks the user for a platform token, as it does today

#### Scenario: Pasted token is kept

- **GIVEN** the credential came from `DT_PLATFORM_TOKEN`
- **WHEN** the user runs an install
- **THEN** dtwiz writes that token, as it does today, and provisions nothing

### Requirement: Logout

When the `oauth-login` feature flag is enabled, `dtwiz auth logout` SHALL remove dtwiz's session and the stored dtwiz token for the environment, SHALL NOT touch dtctl's logins, and SHALL NOT revoke that platform token or delete the service user.

#### Scenario: Logout keeps installed tokens

- **GIVEN** the user is logged in and a dtwiz token is stored and used in an installed config
- **WHEN** the user runs `dtwiz auth logout`
- **THEN** dtwiz's session and stored token for the environment are removed from the machine
- **AND** the platform token still works in the installed config
- **AND** the output says where to revoke it

#### Scenario: Logout without an environment

- **GIVEN** dtwiz has sessions for two environments and no environment is given
- **WHEN** the user runs `dtwiz auth logout`
- **THEN** nothing is removed, and dtwiz asks for `--environment`

### Requirement: Auth status

When the `oauth-login` feature flag is enabled, `dtwiz auth status` SHALL list the environments dtwiz is logged in to, with the login time and any scopes the login wasn't granted, and SHALL NOT print any token.

#### Scenario: Status lists sessions

- **GIVEN** dtwiz has a session for one environment
- **WHEN** the user runs `dtwiz auth status`
- **THEN** the output names the environment and the login time, and contains no token

### Requirement: Feature flag gating

The `auth` command SHALL be hidden from help and SHALL return an error naming `--oauth-login` and `DTWIZ_OAUTH_LOGIN` while the `oauth-login` feature flag is disabled.

#### Scenario: Auth command with the flag off

- **GIVEN** the `oauth-login` feature flag is disabled
- **WHEN** the user runs `dtwiz auth login`
- **THEN** the command fails with an error naming `--oauth-login` and `DTWIZ_OAUTH_LOGIN=true`
- **AND** `dtwiz --help` does not list `auth`

### Requirement: Status shows the credential source

When the `oauth-login` feature flag is enabled, `dtwiz status` SHALL show which credential source is in use, and SHALL NOT print any token.

#### Scenario: Status with a session

- **GIVEN** the `oauth-login` feature flag is enabled and the credential is the provisioned dtwiz token
- **WHEN** the user runs `dtwiz status`
- **THEN** the output shows `dtwiz login`, the service user name, and that the token doesn't expire (dtwiz creates it without an expiry, as QuickStart does)
