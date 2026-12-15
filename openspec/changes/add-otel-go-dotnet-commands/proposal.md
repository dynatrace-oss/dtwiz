# Proposal

## Why

`dtwiz install otel-python`, `otel-node` and `otel-java` let a user instrument one application against a
collector that is already running, without installing or replacing it. Go and .NET can only be instrumented
through `dtwiz install otel`, which always plans a collector install or replacement. A user with their own
collector setup therefore has no instrument-only path for Go or .NET, and the per-language command set is
incomplete. Separately, `install otel-node` never starts the ingest watch after a real run, unlike
`otel-python` and `otel-java`.

## What Changes

- Add `dtwiz install otel-go`: instruments one Go project against the existing collector, without installing,
  replacing or stopping a collector.
- Add `dtwiz install otel-dotnet`: the same for one .NET project.
- Both new commands accept `--project <path>`, the shared `--dry-run` and `--yes` flags, and
  `--service-name <name>`. Like `install otel-python`, the value is recorded in the plan's base environment
  but each launched service keeps the name derived from its entrypoint. This is a known limitation shared
  with `otel-python` and `otel-node`; a later change makes the flag effective for all runtimes.
- Both new commands follow the existing standalone behavior: the OTLP port is read from the existing
  collector config (default `4318` when none exists), and a warning is printed when nothing listens on it.
- After a real, non-dry-run run, both new commands start the ingest watch.
- Fix `dtwiz install otel-node` so it also starts the ingest watch after a real, non-dry-run run.
- Register the telemetry subcommand codes for `otel-go` and `otel-dotnet`.
- Update `README.md`, `skills/dtwiz/SKILL.md` and `CHANGELOG.md`.

No existing command is removed or renamed, and no flag changes on existing commands.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `otel-collector-install`: standalone per-language flows now include Go and .NET, including the `--service-name`
  flag with its known limitation.
- `project-flag`: `--project` is also accepted by `install otel-go` and `install otel-dotnet`.
- `ingest-watch`: the standalone per-language installs, including `otel-go`, `otel-dotnet` and `otel-node`,
  start the watch after a real run, which also fixes the missing watch after `install otel-node`.
- `self-monitoring`: subcommand abbreviations include `otel-go` and `otel-dotnet`.

## Impact

- `cmd/install.go`: two new cobra commands, two `--project` flag registrations, a watch call in the
  `otel-node` handler.
- `pkg/installer/otel/`: a new shared standalone-runtime entry point and two thin exported wrappers.
- `pkg/selfmonitoring/useragent_mappers.go`: two new codes.
- Tests: `cmd/install_test.go`, `cmd/selfmonitoring_test.go`, new unit tests next to the new file.
- Docs: `README.md`, `skills/dtwiz/SKILL.md`, `CHANGELOG.md` under `[Unreleased]`.
- No new dependencies and no Dynatrace API changes.
