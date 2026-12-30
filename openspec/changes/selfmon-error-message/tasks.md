# Tasks

Package layout: sanitising goes in `pkg/selfmonitoring/errormessage.go`; the call site is
`cmd/selfmonitoring.go`. Scope: `error.message` on failed events and the taxonomy spec fix. Not in
scope: error codes or fingerprints, an opt-out switch, an up-to-date category. Test conventions:
`docs/contributing/testing.md` (Arrange / Act / Assert, `TestFunction_Scenario`, `_test` package).

## 1. Sanitised message

- [x] 1.1 Add `SanitizeErrorMessage` and `ErrorMessageProp` in `pkg/selfmonitoring/errormessage.go` (design D2, D3); verify in `pkg/selfmonitoring/errormessage_test.go`: nil error gives "", a plain message is unchanged, platform and classic tokens, bearer header, `key=value`, JSON password and `API_KEY=` are redacted, the home directory becomes `~`, a 5000 character message is unchanged (spec - selfmonitoring-error-taxonomy "Dynatrace token is redacted", "Secret-looking values are redacted", "Home directory is shortened", "Long message is sent whole")

## 2. Failed events carry the message

- [x] 2.1 In `fireSelfMonitoringEventWithError` in `cmd/selfmonitoring.go`, add `error.message` for every category except `user_cancelled` (design D1, D4); verify in `cmd/selfmonitoring_test.go`: unrecognised error keeps its message, a typed error carries its message, a token is redacted, `user_cancelled` has none (spec - selfmonitoring-error-taxonomy "Unrecognised error carries its message", "Message of a classified error", "User cancellation carries no message")
- [x] 2.2 Document `error.message` and the `unknown.*` attributes in `docs/self-monitoring/errors.md` and add a `CHANGELOG.md` entry; verify by reading both against the spec

## 3. Integration

- [x] 3.1 Run `go test ./cmd/ ./pkg/selfmonitoring/` and verify it passes
- [x] 3.2 Run `make lint` and `make markdownlint` and fix findings (`markdownlint` needs Docker or Podman; record it if neither can mount the repo)
- [x] 3.3 Run `openspec validate selfmon-error-message --strict` and verify it reports no errors
- [ ] 3.4 Manual run: `dtwiz install kubernetes --yes --environment https://<env>.apps.dynatrace.com` on a machine without `helm`, then query the tenant for the `dtwiz install kubernetes` events and verify the `failed` event has `error` and `error.message` and no token; record any gap

## Workflow follow-up

- Archive the change once review is done; archive syncs the modified requirement into
  `openspec/specs/selfmonitoring-error-taxonomy/spec.md`.
