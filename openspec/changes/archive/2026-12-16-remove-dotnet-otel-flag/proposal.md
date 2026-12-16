# Proposal

## Why

.NET OpenTelemetry auto-instrumentation shipped behind the `dotnet-otel` feature flag (off by default) while its steps landed: detection, plan and install, launch, and uninstall. All steps are now implemented and covered by e2e tests, so the flag only hides a finished feature. Users have to know to pass `--dotnet-otel` or set `DTWIZ_DOTNET_OTEL=true`, and every other runtime works without one.

## What Changes

- .NET detection, plan, install, launch and uninstall behave like the other runtimes, with no feature flag.
- The `DotNetOtel` flag is removed from the registry: `--dotnet-otel` no longer exists (passing it is an unknown-flag error), `DTWIZ_DOTNET_OTEL` is ignored, and the flag no longer appears in `dtwiz --help` or the `dtwiz status` Feature Flags section.
- `.NET` is no longer offered in the list of languages without automatic detection.
- The "flag off" scenarios (no detection, no plan, no uninstall section) are removed together with the flag.
- **BREAKING**: scripts or CI that pass `--dotnet-otel` now fail with an unknown-flag error. Old: the flag enabled .NET support. New: .NET support is always on and the flag is rejected. The flag was opt-in and experimental, which limits the impact.
- Not in scope: `AllRuntimes` and `Experimental` flags are unchanged; no .NET behavior other than gating changes.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `dotnet-otel-instrumentation`: the "gated by a feature flag" requirement becomes "generally available".
- `dotnet-project-detection`: detection, `--project` selection and the step-1 selection no longer depend on the flag; the flag requirement is renamed.
- `dotnet-instrumentation-plan`: the plan is offered for a selected .NET project unconditionally.
- `dotnet-otel-uninstall`: .NET cleanup always runs as part of `uninstall otel`.
- `feature-flag-registry`: the `DotNetOtel` flag requirement is removed.

## Impact

- **Code**: `pkg/featureflags/featureflags.go` (flag removal), `pkg/installer/otel/otel.go`, `uninstall.go` and `uninstall_dotnet.go` (flag checks removed), `cmd/status_test.go`, and the matching tests including `test/e2e/otel_dotnet_test.go`.
- **Feature flags**: removes `DotNetOtel` (`--dotnet-otel`, `DTWIZ_DOTNET_OTEL`).
- **Docs**: `README.md` and `CHANGELOG.md` (Unreleased: a Changed entry for general availability and a Removed entry for the flag).
- **In-flight changes**: `add-analyze-projects-command` still describes `dotnet` as gated by `DotNetOtel` (proposal, design, tasks and its `project-inventory` delta spec) and needs its own update through `/opsx:update`.
- **Rollback**: revert the change; the flag returns with default off.
