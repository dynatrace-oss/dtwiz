# Tasks

Layout: .NET-specific logic that needs no `otel` types goes in `pkg/installer/otel/dotnet/` (one file per concern, each with its `_test.go`); the adapters that use `ManagedProcess`, `stopProcesses` and the plan stay in `pkg/installer/otel/`. Scope: step 4 only (stop, build, launch, environment, logs, start-up result, outcome). Tests follow `docs/contributing/testing.md` (Arrange / Act / Assert, `TestFunction_Scenario`, test file next to the production file). Tests start no real `dotnet` process, use no network and never touch the real home directory.

## 1. Process listing and stopping

- [x] 1.1 Add the parent process ID to the .NET `Process` type and fill it from a separate lookup (`ps -o pid=,ppid=` on Unix, `ParentProcessId` on Windows) instead of changing the shared `listProcesses` format that Go uses: `dotnet/parentpid.go`, `dotnet_parent_unix.go`, `dotnet_parent_windows.go`; verify in `dotnet/parentpid_test.go` that both line formats parse and that classification is unchanged without the field
- [x] 1.2 Add `dotnet/supervisors.go`: from the matched processes and the full listing, return the processes to stop (matched ones plus parents whose command is `dotnet run|watch` of a stopped service, never dtwiz or unrelated processes); verify in `dotnet/supervisors_test.go`: `dotnet watch` parent included, `dotnet run` parent on Unix, Windows child only (parent not listed), unrelated `dotnet` process kept, dtwiz excluded
- [x] 1.3 Add `dotnet_stop.go` in `otel`: stop the set from 1.2 through an injectable `stopProcesses` seam, report PIDs that could not be stopped and continue; verify in `dotnet_stop_test.go` with a stubbed stop function: stop set passed, failure reported and run continues, nothing running means no output, `GOOS=windows go vet ./pkg/installer/otel/...` is clean

## 2. Build

- [x] 2.1 Add `dotnet/buildrun.go`: run `dotnet build` for a service project through the command-runner seam, without any activation variable in the environment, cancellable through a context, returning a trimmed output on failure; verify in `dotnet/buildrun_test.go`: success, failure keeps the output, activation variables absent from the passed environment, cancelled context returns promptly
- [x] 2.2 Add `dotnet_build.go` in `otel`: build the services whose `Build.NeedsBuild()` is true one after the other, update each service's library from the build result, mark failed services so they are not launched, report failures with the service name; verify in `dotnet_build_test.go`: existing build skipped, one failure does not stop the next build, failed service not launched, interrupted build launches nothing and reports the stopped processes

## 3. Environment, logs and launch

- [x] 3.1 Add `dotnet_env.go` in `otel`: environment of a launched service as the inherited environment without Dynatrace credentials (reusing the Go filter) plus the plan's variables and the service's `OTEL_SERVICE_NAME`; verify in `dotnet_env_test.go`: token variables and token-shaped values removed, activation and exporter variables present, distinct service names, no restoration of previous per-process variables, no token in the result
- [x] 3.2 Add `dotnet/logs.go`: the log directory `<home>/.opentelemetry/dotnet-logs`, outside the installation root and the project, with the file name per service, home injectable; verify in `dotnet/logs_test.go`: path outside the install root, file truncated on a new launch, nothing created in the project
- [x] 3.3 Add `dotnet_launch.go` in `otel`: start each instrumented, non-failed service as `dotnet <absolute library>` with the service project directory as working directory and `cmd.Env` set (the `ManagedProcess` start through an injectable launcher seam), collect the processes, report a start error and continue; verify in `dotnet_launch_test.go`: every instrumented service launched including ones that were not running, unsupported ones not, working directory is the service directory, `cmd.Env` carries the environment from 3.1, paths with spaces, one start error does not stop the others

- [x] 3.4 Make the prerequisite check strict in `pkg/installer/otel/dotnet_prereq.go`: a service needs its exact target major, the note names the installed majors, `DOTNET_ROLL_FORWARD` is not set; verify in `dotnet_prereq_test.go` (newer runtime only is not enough, found-list distinct and sorted, multi-target, netcoreapp) and `dotnet_plan_test.go`, and in the sibling spec "Prerequisite check" and design D3

- [x] 3.5 Direct the instrumentation's own logs to a writable directory (found in the first macOS run: the native profiler aborted every service because it could not create `/var/log/opentelemetry`): set `OTEL_DOTNET_AUTO_LOG_DIRECTORY` to `<home>/.opentelemetry/dotnet-logs/auto-instrumentation` unless the user's environment sets it, via `dotnet.InstrumentationLogDir` and the plan's environment; verify in `dotnet/logs_test.go` and `dotnet_plan_test.go` (variable in the preview, user value kept)

- [x] 3.6 Reject services below the instrumentation's minimum runtime (found in the second macOS run: net8.0 services started but the instrumentation never attached, so no telemetry arrived): `dotNetMinRuntimeMajor = 10` in `dotnet_prereq.go`, a multi-target service requires only frameworks at or above it; verify in `dotnet_prereq_test.go` (net8 rejected with the runtime installed, netcoreapp rejected, multi-target ignores the lower framework) and `dotnet_plan_test.go` (net8 service gets the manual outcome), and in the sibling specs "Prerequisite check" and "Supported application targets"

## 4. Plan execution and preview

- [x] 4.1 Change `Execute` in `dotnet_plan.go`: install or reuse, then stop (1.3), build (2.2), launch (3.3), then the summary through the injectable summary seam; Ctrl+C handling as in the Go plan (handler released before launching); no process is stopped before a successful install; verify in `dotnet_plan_test.go` with all seams stubbed: order of calls, install failure stops nothing, declined or dry run changes nothing
- [x] 4.2 Implement the start-up result and outcome: started services listed from the summary, failed ones with the log pointer, success when at least one started, an error with `InstallFailedError{Step: "dotnet-launch"}` when none did, the walkthrough link only for skipped services and only once, no "not available yet" statement; verify in `dotnet_plan_test.go`: all started, one failed, none started, some services unsupported, everything instrumented shows no link
- [x] 4.3 Update `PrintPlanSteps`: remove the "not performed yet" line, add the single line about the environment and launch profiles when processes are stopped; verify in `dotnet_plan_test.go`: line present with running processes, absent without, removed line gone, a launch step per supported service
- [x] 4.4 Update `otel.go` and `otel_test.go` where the plan outcome was assumed to be the manual outcome (walkthrough link and slug handling), keeping the flag-off behavior unchanged; verify in `otel_test.go`: flag off unchanged, flag on `--yes` runs through the stubbed seams, `--dry-run` runs none of them, decline exits with `ErrInstallCancelled` handling

- [x] 4.5 Give the manual outcome a readable form: "Project X can't be instrumented automatically:" with each service and its reason (or the single reason), the walkthrough link introduced by "For manual instrumentation follow:", and the exporter environment for the local collector (endpoint, `http/protobuf`, delta temporality; no `OTEL_*_EXPORTER`, activation variables, service name or token, per the Dynatrace .NET walkthrough), and a preview line for skipped services (`printManualSteps`, `ManualEnvVars`, `anySkipped` in `dotnet_plan.go`); verify in `dotnet_plan_test.go`: manual outcomes for every reason (project line, link, environment, no leaked variables), mixed project (no whole-project wording, preview line), link shown once

## 5. Documentation and logging

- [ ] 5.1 Add `logger.Debug` lines for the stop set, supervisors found, build commands and results, launch command, working directory and log path (no environment values); verify with `--debug` in the manual run (task 7.2) and that no token appears in the output
- [x] 5.2 Add a `CHANGELOG.md` `[Unreleased]` entry for launching instrumented .NET services behind the flag; verify the entry renders under `[Unreleased]` and run `make markdownlint`

## 6. Specs housekeeping

- [x] 6.1 Refine the sibling unarchived specs so they agree with this change: `dotnet-otel-instrumentation` "Delivery in steps" and "Same plan, confirmation and watch flow", `dotnet-instrumentation-plan` "Outcome until launching ships" (now superseded) and "Walkthrough link in the outcome", and design D4/D6 where they say step 4 will do something else; verify with `openspec validate add-dotnet-otel-instrumentation --strict`, `openspec validate add-dotnet-otel-plan-and-install --strict` and `make markdownlint`
- [x] 6.2 Run `openspec validate add-dotnet-otel-launch --strict`; it passes

## 7. Integration checks

- [ ] 7.1 Run `make test` and `make lint`; both pass, and `GOOS=windows go vet ./...` and `GOOS=linux go vet ./...` are clean
- [ ] 7.2 Manual run on macOS with `DTWIZ_DOTNET_OTEL=true dtwiz install otel` against `examples/dotnet-coffee-shop` with `./run-local.sh` running: services stopped, built if needed, relaunched, listed with PIDs, telemetry reaches the ingest watch, logs in `~/.opentelemetry/dotnet-logs/`, no file created in the project, a service that cannot bind its port reported as failed while the others run; repeat with a service under `dotnet watch`, and with `--dry-run` (nothing changes)
- [ ] 7.3 Repeat on Windows with services started by `dotnet run` and as application hosts: the application host is stopped before the build, no parent `dotnet.exe run` is left behind, paths with spaces work; repeat on Linux where available and record gaps
- [ ] 7.4 Check that credentials never reach a service: run with a platform token in the environment and confirm the launched process's environment has none (for example `/proc/<pid>/environ` on Linux, `ps eww` on macOS)

## Workflow follow-up

- Step 5 (uninstall, including stopping or warning about running instrumented services) gets its own change after this one lands.
- Archive the umbrella change and plan-and-install before or together with this one, so the `dotnet-*` capabilities exist in `openspec/specs/`.
