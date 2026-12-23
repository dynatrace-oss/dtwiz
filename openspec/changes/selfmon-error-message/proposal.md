# Proposal

## Why

A `failed` self-monitoring event reports only an error category, so the tenant shows that a setup or
install failed but not why. Unrecognised errors were also folded into `install_failed`, which made
them indistinguishable from a genuinely failed install step. The taxonomy spec still describes that
old fallback, although the code reports `unknown_error`.

## What Changes

- Every `failed` event carries `error.message`, the failure message dtwiz produced, so the cause is
  readable on the tenant of the person who ran the command.
- The message is sanitised before it is sent: Dynatrace tokens and authorization values are redacted,
  secret-looking `key=value` pairs are redacted, and the user's home directory is shortened to `~`.
- The message length is not capped.
- A `cancelled` event for a user decision (`user_cancelled`) carries no message.
- The taxonomy spec states that an error matching no category is reported as `unknown_error`, with
  `unknown.reason` and `unknown.error_type`, instead of `install_failed`.

No breaking changes. `error.message` is a new property; existing properties and categories keep
their values.

Not in scope: structured replacements for free text (error codes, fingerprints), an opt-out or
opt-in switch for the message, and classifying "configuration already up to date" separately from
`unknown_error`.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `selfmonitoring-error-taxonomy`: an unrecognised error is reported as `unknown_error`, and failed
  events carry the sanitised error message.

## Impact

- **Code**: `cmd/selfmonitoring.go` (`fireSelfMonitoringEventWithError`),
  `pkg/selfmonitoring/errormessage.go` (new), with tests in `cmd/selfmonitoring_test.go` and
  `pkg/selfmonitoring/errormessage_test.go`.
- **Feature flags**: none.
- **Self-monitoring**: new event body property `error.message` on `failed` events. It is not part of
  the `User-Agent`.
- **Dependencies**: none.
- **Docs**: `docs/self-monitoring/errors.md`, `CHANGELOG.md`.
- **Rollback**: revert the change. Events return to category-only failures. Nothing is stored
  outside the tenant's events.
- **Follow-ups**: a failure such as "configuration already up to date" ends a run without an error
  but is reported through the `unknown_error` fallback; it needs its own category.
- **Privacy**: the message is free text. Redaction covers credentials and the home directory only,
  so hostnames and paths outside the home directory can still appear in it.
