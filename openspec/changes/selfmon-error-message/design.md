# Design

## Context

See proposal.md - Why. The change is already implemented; this document records the decisions.

- `cmd/selfmonitoring.go` funnels every failure and cancellation through
  `fireSelfMonitoringEventWithError`, which classifies the error with `selfmonitoring.ClassifyError`
  and copies the returned attributes into `EventParams.ExtraProps`.
- `ExtraProps` are merged into the event body last (`buildEventProps` in
  `pkg/selfmonitoring/eventbody.go`) and are never written to the `User-Agent`, so a long value
  cannot exceed the 64-character capture limit.
- Events are sent to the tenant of the person running dtwiz, with that person's credentials.
- `ClassifyError` already returns `unknown_error` for unmatched errors; the taxonomy spec was not
  updated when that landed.

## Goals / Non-Goals

**Goals:**

- Show the cause of a failure in the tenant, for every error category.
- Keep credentials out of the event even though free text is sent.

**Non-Goals:**

- Guaranteeing that the message holds no personal data. Redaction covers credentials and the home
  directory only; hostnames and other paths stay. Eliminating them needs structured replacements
  (error codes, fingerprints), which is a follow-up change if the free text proves unacceptable.
- A switch to turn the message off. The decision is that the message is sent; a switch can follow if
  needed.
- Classifying "configuration already up to date" outside `unknown_error`. A separate category change.

## Decisions

### D1. The message is attached where the event is built, for every category

`fireSelfMonitoringEventWithError` adds `error.message` after classification, instead of
`ClassifyError` returning it as an attribute. The cause of a failure is wanted for typed errors too
(an HTTP error body, tool stderr), whose own attributes carry only a short reason.

- *Alternative:* add the message only in the `unknown_error` fallback (rejected because typed errors
  would still hide the cause).
- *Alternative:* return it from `ClassifyError` (rejected because the classifier would then mix
  category rules with sanitising, and its table tests would all need the message).

### D2. Sanitising lives in its own file, `pkg/selfmonitoring/errormessage.go`

```go
const ErrorMessageProp = "error.message"
func SanitizeErrorMessage(err error) string // "" for nil
```

It redacts Dynatrace tokens (`dt0<letter><2 digits>.<id>[.<secret>]`), `Bearer`/`Api-Token`/`Basic`
values, and the value of `token`, `secret`, `password`, `passwd`, `api_key`, `authorization` pairs
written as `key=value`, `key: value` or `"key":"value"`. It replaces the home directory with `~` and
removes invalid UTF-8. The marker is `[redacted]`.

- *Alternative:* an allowlist that sends only known message templates (rejected for this change
  because the goal is to read arbitrary causes; kept as a follow-up).
- *Alternative:* redact hostnames and all absolute paths as well (rejected because it removes the
  detail needed to diagnose, and a regex cannot cover every shape reliably).

### D3. The message is not capped

The whole message is sent so the cause is never cut off. This was chosen explicitly over a 2000
character cap.

- *Alternative:* cap the length (rejected because the useful part of a command failure is often at
  the end of long output).
- *Alternative:* keep the head and the tail (rejected for now; it can be added if event rejection is
  observed).

### D4. User cancellation carries no message

When the classified category is `user_cancelled`, no message is attached: declining a prompt is a
decision, not a failure, and its error text says nothing useful.

- *Alternative:* attach it to every `failed` and `cancelled` event (rejected because it adds noise to
  a category that never needs explaining).

### D5. The spec fix for `unknown_error` travels with this change

The "Unrecognised error" scenario is rewritten to `unknown_error` and a "Failed install step"
scenario keeps the `install_failed` behavior that the old scenario also described. Both are in one
MODIFIED requirement because the old scenario covered the two cases.

- *Alternative:* a separate change for the stale scenario (rejected because the requirement text is
  edited here anyway and the two changes would conflict on the same block).

## Risks / Trade-offs

- [The message holds personal or environment data that redaction does not cover] → Documented in
  `docs/self-monitoring/errors.md`; the event goes to the user's own tenant. Accepted for this
  change; the structured follow-up replaces it if required.
- [A secret format is missed by the patterns] → `TestSanitizeErrorMessage_RedactsSecrets` covers each
  known shape; new shapes are added there. Accepted that unknown formats can pass.
- [A very long message makes the Events API reject the whole event, and the send error is only
  logged at debug level] → Not verified against the API's documented limit. Accepted; if observed,
  switch to D3's head-and-tail alternative.
- [In-flight changes] → `oauth-login` and `add-analyze-projects-command` do not touch
  `pkg/selfmonitoring` or `fireSelfMonitoringEventWithError`.

## Open Questions

None blocking.
