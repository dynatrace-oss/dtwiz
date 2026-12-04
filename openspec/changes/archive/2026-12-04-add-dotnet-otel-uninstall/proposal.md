# Proposal

## Why

`dtwiz install otel` with `DTWIZ_DOTNET_OTEL` installs the upstream OpenTelemetry .NET instrumentation into `~/.opentelemetry/dotnet`, launches the user's services from it and writes their output to `~/.opentelemetry/dotnet-logs`. `dtwiz uninstall otel` removes the collector and the Python, Node.js, Go and Java artifacts but knows nothing about .NET, so these files and running services stay on the machine. Uninstall must leave no .NET leftovers that dtwiz added.

## What Changes

- `dtwiz uninstall otel` gains a **.NET section**, shown in the preview and applied after the existing confirmation. It is behind the `DTWIZ_DOTNET_OTEL` feature flag, like the rest of the .NET support: with the flag off, `uninstall otel` behaves exactly as it does today and does not look for .NET artifacts.
- The section lists and, on confirmation, removes everything dtwiz added for .NET on the machine:
  - the instrumentation directory (`~/.opentelemetry/dotnet`);
  - the service log directory (`~/.opentelemetry/dotnet-logs`), which includes the instrumentation's own logs;
  - the record of launched services (new, see below);
  - and, before the directories go, **stops the services dtwiz launched** that are still running so no process keeps the removed instrumentation loaded.
- dtwiz **records each service it launches** (service name, project directory, built library, PID and process start time) in a dtwiz-owned file. Uninstall stops a process only when its PID **and** start time match a record, so it stops exactly the processes dtwiz started and never one the user started, even from the same library.
- `--dry-run` prints the section and changes nothing; `--yes` skips the prompt, as for other runtimes.
- Not removed, by design: the user's projects (sources, `bin/`, `obj/`) and anything the user created; the parent `~/.opentelemetry` directory is removed only when empty.
- **No breaking changes.**

## Capabilities

### New Capabilities

- `dotnet-otel-uninstall`: what `dtwiz uninstall otel` finds, previews, stops and removes for .NET, and what it leaves.

### Modified Capabilities

- `dotnet-otel-instrumentation`: "Delivery in steps" described rollout order, not behavior, so it is removed; its manual-steps rule moves into "Supported application targets".
- `dotnet-instrumentation-launch`: dtwiz records the services it launches.

## Impact

- **Code (in follow-up implementation)**:
  - `pkg/installer/otel/dotnet/`: location of the launch record, read/write/prune helpers, and the list of directories dtwiz owns (reusing `DefaultRoot`, `DefaultLogDir`);
  - `pkg/installer/otel/uninstall_dotnet.go` (new): a .NET `RuntimeCleaner` for processes plus detection, preview and removal of the directories; wired into `UninstallOtelCollector` in `uninstall.go` (empty-check, preview, removal);
  - `pkg/installer/otel/dotnet_launch.go`: record a service after it started.
- **Flag**: `DTWIZ_DOTNET_OTEL` gates install, launch and uninstall alike. With the flag off, .NET leftovers from an earlier flag-on run are not touched; the user sets the flag again to remove them.
- **Docs**: `CHANGELOG.md` `[Unreleased]`; the `dotnet-otel-instrumentation` walkthrough text if it mentions manual cleanup.
- **Dependencies**: none new.
- **Depends on**: `add-dotnet-otel-launch` (launch and log directory). That change is archived on the parent branch; this change is written as if it already were, so its deltas target the consolidated specs.
