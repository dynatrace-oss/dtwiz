# Design

## Context

Steps 1-3 are implemented and ready: detection, the plan (`DotnetInstrumentationPlan` in `pkg/installer/otel/dotnet_plan.go`) with its preview, and the installation into `~/.opentelemetry/dotnet`. `Execute` today installs or reuses the instrumentation and ends in the manual-steps outcome. The preview already lists stop, build, environment and one launch line per service, and ends with "Stopping, building and launching are not performed yet". See proposal.md for the motivation.

What already exists and is reused:

- The plan knows per service: `Instrumented`, `ServiceName`, `Build` (existing library, needs build, stale) and `LaunchCommand` (`dotnet <library>`); the plan holds `EnvVars` (activation plus exporter, without the service name) and `Project.RunningProcessIDs`.
- `stopProcesses`, `StartManagedProcess` and `PrintProcessSummary` in `pkg/installer/otel`, and the injectable seams the Go plan uses (`goStopProcessesFn`, `goLaunchFn`, `goSummaryFn`).
- The Go plan's credential filtering for the launched environment (`goServiceEnv`, `goSensitiveEnv`, `isDynatraceToken`). Because it is not Go-specific, it moves unchanged to the `environment` package as `environment.LaunchServiceEnv` (`sensitiveEnv`, `isDynatraceToken`) in `pkg/installer/otel/environment/launch.go`, shared by Go and .NET. Credential policy stays in one place. The move is a separate housekeeping commit from the .NET logic.

Observed behavior of the other runtimes:

| Runtime | Stops | Launches | Environment |
| --- | --- | --- | --- |
| Python | all matched PIDs | every entrypoint | `os.Environ()` plus `OTEL_*` |
| Go | only the replaced processes | every service in the plan | `os.Environ()` without credentials plus `OTEL_*` |

Observed on Windows (design D4 of `add-dotnet-otel-instrumentation`): `Win32_Process` has no working directory; `dotnet run` runs as a parent `dotnet.exe run` (no project path in its command line, so not matched) and a child application host whose executable path is in the project.

## Goals / Non-Goals

**Goals:**

- A confirmed .NET plan ends with running, instrumented services and the normal ingest watch, on Linux, macOS and Windows.
- Behavior that matches Python and Go wherever there is no .NET-specific reason to differ.
- No credential in the services' environment, on disk or in the preview.

**Non-Goals:**

- A `dtwiz install otel-dotnet` subcommand. The interactive flow with `--project` is enough, as for Go.
- Restoring the previous process's environment or applying `launchSettings.json` profiles.
- Uninstall (step 5), IIS, Windows services, .NET Framework, containers.

## Decisions

### D1. Launch every supported service

Like Python and Go, every service the plan marks as instrumented is launched, whether or not it was running. *Alternative:* launch only the services that were running (rejected by the maintainer: it would differ from the other runtimes, and "instrument the project" should mean the project). *Consequence:* a solution that has services the user did not run, such as a load generator, starts all of them. The preview already shows this, so the user sees it before confirming.

### D2. Stop the matched processes plus their supervisors

`Project.RunningProcessIDs` from detection are stopped through `stopProcesses` (SIGINT with escalation on Unix, kill on Windows), after the install and before the build, as the preview order already says. Supervisors need extra care:

- **`dotnet run`**: on Unix the parent shares the project working directory and is matched itself. On Windows only the child is matched; the parent exits when its child does, which is observed, so no extra step is needed there.
- **`dotnet watch`**: the supervisor stays alive when its child is killed and restarts the child on the next file change. Stopping must include the supervisor. The process listing therefore records the parent process ID (`ps -o ppid` on Unix, `ParentProcessId` from `Win32_Process` on Windows), and the stop set is the matched processes plus any parent whose command line is a `dotnet run|watch` invocation.

*Alternatives:* stop only the matched PIDs (leaves `dotnet watch` restarting services, which then collide with the new launch); stop everything that is a `dotnet` process in the directory (kills unrelated tools). Parent lookup is the narrowest rule that handles watch.

Stop failures are reported with the PID and do not abort the run, as in the other runtimes; a service that still holds its port then shows up as a failed start.

### D3. Build through the `dotnet` CLI, per service, without activation

A service whose `Build.NeedsBuild()` is true is built with `dotnet build <project file> --nologo -v quiet` from the project directory, with dtwiz's environment and none of the activation variables, so the build is not profiled. Builds run one after the other; one failing build is reported with its output (trimmed) and skips only that service's launch. The build runner sits in `pkg/installer/otel/dotnet/` (no import from `otel`) behind the same command-runner seam the install code uses, so tests stub it. Build output directories are the user's, as the umbrella spec allows. *Alternative:* build the solution once (rejected: builds services the plan does not instrument, and one failure would fail all).

A Ctrl+C cancels the context passed to the build and, as in the Go plan, the handler is released before launching, because launching does not look at the context.

### D4. Launch as `dotnet <library>` in the service's directory

The command is the plan's `LaunchCommand` resolved to an absolute library path, run with the working directory set to the service's project directory. ASP.NET Core takes its content root from the working directory, so launching from the solution directory would break `appsettings.json` and `wwwroot`. The library path comes from `Build.Library` after the build, so a service built by dtwiz is launched from the library the build produced. `dotnet <library>` is used, not the application host: it needs no platform-specific executable name and works for the framework-dependent applications that are in scope.

### D5. Environment: dtwiz's, minus credentials, plus instrumentation

`env = os.Environ() − credentials + plan.EnvVars + OTEL_SERVICE_NAME`, passed through `cmd.Env` only. The credential filter is the one shared with Go, `environment.LaunchServiceEnv` (named sensitive variables and any value shaped like a Dynatrace token). The token is never needed because services send to the local collector, which holds the credentials; that refines the "pass the token via `cmd.Env` only" wording of the first plan, which predates the collector design. The preview keeps using the redacting formatter. *Not done, on purpose:* restoring the stopped process's environment (not readable on Windows; Python and Go do not either) and applying `launchSettings.json` (`dotnet <library>` ignores it, unlike `dotnet run`). The preview says so once when processes are stopped.

### D6. Logs outside the project and outside the installation root

Output goes to `<home>/.opentelemetry/dotnet-logs/<service>.log`. Not inside `~/.opentelemetry/dotnet`, because installation replaces that directory as a whole, and not inside the project, because the umbrella spec forbids changes to it (Python's log-in-project behavior is not followed). The file is truncated on each launch; two projects with the same service name share a file, which is acceptable because only the latest launch matters. *Alternative:* a per-project subdirectory (rejected as noise for a single-user tool).

### D7. Result and exit status like Go

`StartManagedProcess` per service, one `PrintProcessSummary` with the existing settle delay, the same classification (started, failed at start-up). All services failing is an error carrying `InstallFailedError{Step: "dotnet-launch"}` as Go does; a partial failure is reported but the command succeeds, because the ingest watch can still show data. Python returns an error on a partial failure; Go does not. Go's choice is followed since it is the more recent one.

### D8. Outcome and preview wording

`PrintPlanSteps` drops the "not performed yet" line and gains one line when processes are stopped (D5). `Execute` drops "Automatic launch ... not available yet"; the walkthrough link is printed only for the services the plan skipped, and not at all when none were. The `otel.go` flow keeps passing the plan to the same post-install steps (ingest watch) as for other runtimes, which the plan-and-install change already wires for the manual outcome.

### D9. Strict runtime check instead of roll-forward

The step 2 prerequisite check used to accept a newer installed major, but `dotnet <library>` of a `net8.0` application fails on a machine that has only .NET 10 unless the runtime rolls forward. Launching is the first time this matters, so the check is now strict: the installed runtimes must include exactly the service's target major, and the note names what is installed (`requires .NET 6 runtime, not installed (found .NET 8)`). `DOTNET_ROLL_FORWARD` is not set. *Alternatives:* set `DOTNET_ROLL_FORWARD=Major` for the launched process (rejected by the maintainer: it changes how the application runs relative to how the user runs it); leave it and let the service crash at start-up (rejected: the failure would only show after the stop and build). *Consequence:* fewer services are instrumented on machines with only a newer runtime, and they are reported up front with their reason. The spec change lives in `dotnet-instrumentation-plan` ("Prerequisite check") of the sibling change.

### D10. Minimum runtime version of the instrumentation

Found in the first real launch: on .NET 8 the services started, but the instrumentation never attached (the native profiler logs `Failed to attach profiler: Not supported .NET version (lower than 10.0)` and the startup hook reports `8.0.34 is not supported`), so the user saw a successful launch and no telemetry. A running process proves nothing about the instrumentation, so the minimum has to be checked before launching. The prerequisite check therefore rejects a service whose target frameworks are all below .NET 10 (`targets .NET 8, the instrumentation needs .NET 10 or newer`) and, for multi-target services, requires only the frameworks that meet the minimum. The value is a constant (`dotNetMinRuntimeMajor`) because dtwiz installs the latest upstream release, whose minimum can change; the constant is revisited when it does: the source is the upstream release notes (<https://github.com/open-telemetry/opentelemetry-dotnet-instrumentation/releases>), and a weekly workflow (`dotnet-instrumentation-minimum.yml`) opens an issue when upstream publishes a release newer than `dotNetMinRuntimeReviewedRelease`; whoever picks it up reads the notes and bumps the constants. *Alternatives:* read the minimum from the release (rejected: it is not published in machine-readable form); detect a failed attach after launch by reading the instrumentation's native log (not chosen now; it would find any attach failure, but only after the services were stopped and restarted; see Open Questions).

### D11. Seams for tests

As in the Go plan, replaceable package variables: stop (`stopProcesses`), build runner, launcher (returns `*ManagedProcess`), summary, and the process lister used for parent lookup. Tests never start a real `dotnet` process, never use the network and never touch the real home directory.

### D12. Test projects, mobile apps and Aspire AppHosts are not services

Service classification (step 1) also skips test projects recognized by a test SDK or test framework package reference (`Microsoft.NET.Test.Sdk`, `xunit*`, `MSTest*`, `NUnit*`, `TUnit*`) or a `*.Tests` name, mobile client apps (`UseMaui`, `Microsoft.Maui.*`, `-android`/`-ios`/`-maccatalyst` frameworks) and Aspire AppHost projects (`Aspire.Hosting.AppHost`), because launching every supported service would otherwise start them. A project that contains an AppHost ends in the manual-steps outcome: the AppHost starts the services, so it has to be started with the instrumentation environment. The project list shows each project's target frameworks, without checking installed runtimes.

### D13. Build output lookup covers artifacts output and asks MSBuild

A built library is also found in the artifacts output layout (`artifacts/bin/<project>/<configuration>[_<framework>]/<assembly>.dll`) when the repository uses `UseArtifactsOutput`. After a build the exact path is taken from MSBuild (`dotnet msbuild -getProperty:TargetPath`), then from that search; a build that leaves no library is an error, so a service is never launched from a library that does not exist.

### D14. Decisions of this change that supersede earlier steps

Recorded here because the archived sibling changes are not edited: the plan's `Execute` launches the services and the manual outcome remains only for services that are not instrumented automatically (D8); the launched services never get a token (D5); the runtime check is strict, exact major, without `DOTNET_ROLL_FORWARD` (D9); the minimum runtime is .NET 10 (D10).

## Risks / Trade-offs

- **Launch-all starts services the user did not run, and services that read `PORT` from their own environment collide** (the coffee-shop example: with no `PORT`, several services want the default port). → The preview lists every launch before confirmation; start-up failures are reported per service with the log pointer and do not stop the others. Not solved here: per-service environment configuration would be a separate feature.
- **`dotnet <library>` ignores `launchSettings.json`** (`ASPNETCORE_ENVIRONMENT`, other variables), so a service behaves differently than under `dotnet run`. → Stated once in the preview. The one profile setting that is applied is the listen address: without it every service binds port 5000 and all but one crash (seen with eShop). The HTTP `applicationUrl` is used, a free port when it is taken or missing, and a `ASPNETCORE_URLS`-style variable set by the user wins. HTTPS addresses are skipped (developer certificate prompt). A later change may apply the rest of the profile.
- **Aspire apps are not launched service by service.** The AppHost provides the endpoints, connection strings and dependencies (databases, brokers), so the individual services cannot work alone. → The plan ends in the manual-steps outcome and says to start the AppHost with the instrumentation environment. Launching the AppHost instrumented is left to a later change.
- **Stopping before the build** leaves the user without a service if the build then fails. → The failure is reported with the service name and output; this is the order the plan spec already fixed, because on Windows the executable is locked until the process is gone.
- **Parent-process lookup adds a field to the process listing** shared by .NET only (the .NET `Process` type). → The field is optional and the classifier ignores it; Go and Java listings are untouched.
- **Services outlive dtwiz.** They are started like the other runtimes' services; stopping them later is step 5's concern (uninstall must stop or warn). → Tracked as a step-5 follow-up in the proposal.
- **`dotnet watch` supervisors:** killing a supervisor whose command line was only inferred could stop a tool the user wanted. → Only parents whose command is `dotnet run|watch` of a stopped service are stopped.

## Migration Plan

Ships behind the existing flag; no data migration. Rollback is leaving the flag off or reverting the change. The "until launching ships" requirements of the consolidated specs are superseded through delta specs of this change (task 6.1), which are applied when it is archived.

## Open Questions

- Whether to check the instrumentation's native log after launch for `Failed to attach profiler`. Unknown frameworks are launched with a preview note instead (see `dotnet-instrumentation-plan`, "Unknown target framework"); the log check would catch every attach failure but adds a start-up step. Not decided.
- Whether the settle delay (3 s) is long enough for ASP.NET services that bind their port after migrations; revisit after the first manual run. It changes no spec text.
