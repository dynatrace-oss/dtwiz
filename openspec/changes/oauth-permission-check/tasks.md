# Tasks

## 1. Prerequisites

- [ ] 1.1 Confirm the platform API for checking a user's effective IAM permissions on a tenant, its required scope, and whether dtwiz's OAuth clients need that scope added. Record the result in this change before task 2.

## 2. Permission check

- [ ] 2.1 Check the provisioning permissions before the first IAM write, fall back to today's 403 handling when the check can't run, and reuse the "provisioning not allowed" message. Verify with tests against a fake API for each scenario in the "Permission check before provisioning" requirement, asserting no IAM write happens when a permission is missing.
- [ ] 2.2 Name missing permissions in `dtwiz auth login` and `dtwiz auth status`. Verify with `cmd` tests asserting the output and that no token appears.

## 3. Integration check

- [ ] 3.1 Run `make test` and `make lint`. On a snapshot build with `DTWIZ_OAUTH_LOGIN=true`, log in as a user with the permissions and as one without, on macOS and Linux. Confirm the first gets a token and the second gets the message with nothing created in the tenant.
- [ ] 3.2 Add an `[Unreleased]` CHANGELOG entry.

## Workflow follow-up

- [ ] Archive the OpenSpec change in the last implementation PR.
