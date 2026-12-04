# Tasks

## 1. Launch record

- [x] 1.0 In `pkg/installer/otel/dotnet/` add `starttime.go` with `ProcessStartTime(pid)` (Unix `_unix.go`: `ps -o lstart= -p`; Windows `_windows.go`: creation date via PowerShell/WMI; stubbable through the existing command runner seam) and a `SameStart(a, b)` comparison with one-second tolerance; verify with `starttime_test.go` (parsing, tolerance, unreadable output returns an error)
- [x] 1.1 In `pkg/installer/otel/dotnet/` add `servicerecord.go`: record path (`~/.opentelemetry/dtwiz/dotnet-services.json`), `Record` (name, directory, library, PID, start time), read, write (atomic, replaces an entry with the same service and directory) and remove, with the path overridable for tests; verify with `servicerecord_test.go` (round trip, replace, unreadable file ignored, missing file)
- [x] 1.2 In `pkg/installer/otel/dotnet_launch.go` record a service (with its PID and start time) after it started successfully; a write failure is logged with `logger.Debug` and does not fail the launch; verify with a test in `dotnet_launch_test.go` for started, failed-to-start and unwritable-record cases

## 2. Detection

- [x] 2.1 Add `uninstall_dotnet.go` with `findDotnetArtifacts()` returning the existing paths among the instrumentation directory, the log directory and the record; verify with `uninstall_dotnet_test.go` using temporary directories (all present, only logs, none)
- [x] 2.2 Add `dotnetCleaner` (`Label()` returning ".NET", `DetectProcesses()`): running processes whose PID and start time both match a record (a process whose start time cannot be read is not matched); a failed process scan yields nil like other cleaners; register it in `runtimeCleaners`; verify that a user's other library, the same library started by hand, a reused PID with a different start time, an unreadable start time, an exited service and dtwiz itself are not selected (`uninstall_dotnet_test.go`, stubbing `listProcessesFn` and the start-time reader)

## 3. Preview and removal

- [x] 3.1 Add `printDotnetUninstallSection` listing each path to remove; wire detection into `UninstallOtelCollector` (`uninstall.go`) including the nothing-to-remove condition; verify with a dry-run test that prints the section and changes nothing
- [x] 3.2 Add `removeDotnetArtifacts`: remove after the processes were stopped, use `removeWithRetry`, skip absent paths, warn and continue on failure, then `removeIfEmpty` the dtwiz registry directory and `~/.opentelemetry`; call it from `UninstallOtelCollector`; verify that files of other runtimes in the shared parent stay, and a failing path does not stop the rest (`uninstall_dotnet_test.go`)
- [x] 3.3 Verify that nothing inside a project directory (`bin/`, `obj/`, sources) is touched, and that a second run reports nothing for .NET (`uninstall_dotnet_test.go`)

## 3b. Feature flag

- [x] 3b.1 Gate the .NET step in `UninstallOtelCollector` (detection, nothing-to-remove check, preview section, process stopping, removal) on `featureflags.IsEnabled(featureflags.DotNetOtel)`; with the flag off nothing .NET is read or touched; verify in `uninstall_dotnet_test.go` / `uninstall_test.go` with the flag on and off (flag off with artifacts present: no section, nothing removed, no process stopped, output unchanged from before)

## 4. Cross-platform and quality

- [x] 4.1 Run `GOOS=windows go vet ./...` and `GOOS=linux go vet ./...`; both are clean. Paths use `filepath.Join`; process matching ignores letter case and separator style as in `dotnet.MatchPIDs`
- [x] 4.2 Run `make test` and `make lint`; both pass
- [x] 4.3 Add a `CHANGELOG.md` `[Unreleased]` entry (uninstall removes .NET instrumentation, logs, launch record and launched services) and run `make markdownlint`

## 5. Manual checks

- [ ] 5.1 On macOS: `DTWIZ_DOTNET_OTEL=true dtwiz install otel` against `examples/dotnet-coffee-shop`, then `dtwiz uninstall otel --dry-run` (preview lists services, directories, record; nothing changes), then `dtwiz uninstall otel`: services stopped, `~/.opentelemetry/dotnet`, `~/.opentelemetry/dotnet-logs` and the record gone, project directory unchanged (`git status` in the example), a second run reports nothing
- [ ] 5.2 Repeat with a user-started process of the same library running (it stays running) and with the flag unset (nothing .NET is shown or removed; setting the flag again removes it); repeat on Windows and record gaps (locked files, paths with spaces)

## Workflow follow-up

- `add-dotnet-otel-launch` is archived on the parent branch; this change assumes that. Archive this change after the branch is merged so its deltas apply cleanly.
- Offer, as a separate housekeeping change, moving directory handling of the runtimes onto the `RuntimeCleaner` interface.
