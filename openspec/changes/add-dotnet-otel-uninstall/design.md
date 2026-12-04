# Design

## Context

See `proposal.md` for motivation. Observed state of the code:

- Everything dtwiz puts on the machine for .NET lives at fixed locations in the home directory, defined in `pkg/installer/otel/dotnet`: the instrumentation in `DefaultRoot()` (`~/.opentelemetry/dotnet`) and the service logs, including the instrumentation's own, in `DefaultLogDir()` (`~/.opentelemetry/dotnet-logs`, `auto-instrumentation/` below it).
- Nothing is written into the user's projects except what `dotnet build` produces (`bin/`, `obj/`); activation is by environment of the launched process only, so there is no profile or project file to revert.
- `UninstallOtelCollector` (`pkg/installer/otel/uninstall.go`) scans, previews, confirms and removes per runtime. Process stopping is generic through the `RuntimeCleaner` interface (`uninstall_runtime.go`), as `goCleaner` does for Go; directory handling is wired by hand in the function (Go: `findGoOtelDirs`, `removeGoArtifacts`).
- Launched services are `dotnet <library>` started by `launchDotnetService`. Their command line is identical to one the user typed, and the activation variables are in the environment, which cannot be read portably (not on Windows without elevation, and unreliable on macOS).
- dtwiz starts `dotnet <library>` itself, with no `dotnet watch`/`dotnet run` parent, so there is no supervisor of a launched service to stop; stopping one that belongs to the user would break "only what dtwiz started".

## Goals / Non-Goals

**Goals:**

- After `dtwiz uninstall otel`, nothing that dtwiz added for .NET remains: files, directories, running services, the record.
- Stop only services dtwiz launched.
- Same UX as other runtimes: preview, one confirmation, `--dry-run`, `--yes`.

**Non-Goals:**

- Cleaning the user's projects (`bin/`, `obj/`): they come from the user's build and may be in use by the IDE.
- A separate `dtwiz uninstall dotnet` command; the flow stays inside `uninstall otel`, like Go.
- Restarting the stopped services without the instrumentation. The user starts them as they normally do.
- IIS, Windows services, .NET Framework (as in the launch change).

## Decisions

### 1. Identify launched services with a launch record keyed by PID and start time

dtwiz writes a record at launch (`~/.opentelemetry/dtwiz/dotnet-services.json`: name, project directory, absolute library path, PID, process start time). Uninstall stops a running process only when its PID **and** start time equal a record. The library path is kept for the preview and as a sanity check, not as the identity.

- **Why:** the command line alone cannot tell a dtwiz-launched `dotnet App.dll` from the user's own; reading each process's environment for `DOTNET_STARTUP_HOOKS` is not portable.
- **Alternatives:** (a) stop every .NET process of every project — too broad, kills the user's work; (b) read environments (`/proc/<pid>/environ`, `ps eww`) — no Windows equivalent; (c) match on library path alone — a process the user starts by hand from the same library would be stopped too, which is not acceptable; (d) PID alone — PIDs get reused. PID plus start time is unique per process, so only the exact process dtwiz started matches.
- **Start time source:** read right after the start through a small per-platform helper (Unix: `ps -o lstart= -p <pid>`, Windows: process creation date through PowerShell/WMI, in `_unix.go` / `_windows.go` files), and read the same way at uninstall; values are compared as normalized timestamps with one-second tolerance. If it cannot be read at either time, the process is not matched (fail safe: never stop what cannot be proven to be ours).
- The record sits beside the existing registry of dtwiz (`~/.opentelemetry/dtwiz/`), in its own file, because `instrumented-dirs.json` holds directories only. It is removed with the .NET section and the directory when empty.

### 2. A .NET `RuntimeCleaner` for processes, explicit code for directories

Add `dotnetCleaner` to `runtimeCleaners` so process preview and stopping come for free. Directory detection and removal go in a new `uninstall_dotnet.go` (`findDotnetArtifacts`, `printDotnetUninstallSection`, `removeDotnetArtifacts`), called from `UninstallOtelCollector` next to the Go calls, including in the nothing-to-remove check.

- **Alternative:** extend `RuntimeCleaner` with directory methods and refactor Go, Node.js and Java onto it. Cleaner, but a refactor of working code in the same diff; **flag as a follow-up** instead (moving code and changing logic stay separate).

### 3. Order: stop first, then remove

Processes are stopped before the directories are removed, so a service does not keep a deleted startup hook loaded and on Windows no DLL is locked. Removal retries through the existing `removeWithRetry`. A failure on one path warns and continues.

### 4. Remove whole dtwiz-owned directories, not file lists

The instrumentation and log directories are dtwiz-owned by construction (`DefaultRoot`, `DefaultLogDir`), so they are removed as a whole. `~/.opentelemetry` itself is removed with `removeIfEmpty` only, since the Go tool and the Java agent live there too.

### 5. Behind the feature flag

The .NET section is gated by `featureflags.DotNetOtel` (`DTWIZ_DOTNET_OTEL`), like install and launch. The whole step is skipped when the flag is off: no detection, no preview section, no removal, and it does not count toward the nothing-to-remove check. `uninstall otel` then behaves as before this change.

- **Why:** the .NET support is not released. Gating keeps new code, including process stopping, off the path of every user who did not opt in, so an unreleased feature cannot affect the uninstall of the other runtimes.
- **Trade-off:** a user who ran with the flag on and later off keeps the leftovers until they set the flag again. Acceptable while the feature is experimental; revisit when the flag is removed.

## Risks / Trade-offs

- [Start time cannot be read, so a launched service is left running] → Fail safe by design; the preview says how many recorded processes could not be verified and the section tells the user to stop them manually. Debug log names the reason.
- [Services launched before the record existed are not found] → The flag-gated launch has not shipped, so none exist in the field; the instrumentation directory is still removed. Documented in the changelog.
- [Leftovers stay when the flag is turned off after use] → By design (decision 5); the user sets the flag again and runs `uninstall otel`. Mention it in the changelog entry.
- [Record write fails (read-only home)] → Launch continues; uninstall then cannot find the service and the section lists no process. Debug log names the failure.
- [Directory locked on Windows] → `removeWithRetry`, then a warning with the path.

## Migration Plan

Nothing to migrate. Rollback is reverting the change; the record file is ignored by older versions. `add-dotnet-otel-launch` is treated as already archived (it lands on the parent branch), so the deltas here target the consolidated specs.

## Open Questions

- Should `bin/` and `obj/` that dtwiz's build created be offered for removal? Assumed no (Non-Goal) — they are indistinguishable from the user's own builds.
