# Proposal

## Why

Steps 1-3 of .NET auto-instrumentation (`add-dotnet-otel-instrumentation`, `add-dotnet-otel-plan-and-install`) detect .NET projects, show a plan and install the upstream instrumentation, but then stop at "Automatic launch of .NET services is not available yet; manual steps follow". The user still has to stop their services and restart each one with the activation environment by hand, so no telemetry arrives. Step 4 closes that gap: dtwiz stops the project's running services, builds what needs building and launches every supported service with the instrumentation active, as it already does for Python, Node.js, Java and Go.

## What Changes

- Specify **step 4: stop, build and launch**, run after the confirmation of the existing plan preview:
  - stop the project's running .NET processes, including a `dotnet watch` or `dotnet run` parent that would otherwise restart or outlive the stopped service;
  - build the services that need it, without the instrumentation environment, with a failure of one service not blocking the others;
  - launch **every supported service** of the project (not only those that were running, like Python and Go) as `dotnet <library>` from its own project directory, with the activation and exporter environment and its own service name;
  - send each service's output to a log file outside the project and outside the instrumentation directory;
  - report each started service with its name and PID, report a service that exits during start-up as failed, and fail the command only when no service started;
  - finish with the ingest watch, as the other runtimes do.
- Specify the environment of a launched service: the activation and exporter variables from step 3, `OTEL_SERVICE_NAME`, the inherited environment **without Dynatrace credentials** (the local collector holds them), and no restoration of the stopped process's own environment or `launchSettings.json` profile. The preview says this once.
- Replace the "outcome until launching ships" behavior of the plan: the manual-steps outcome (walkthrough link) remains only for services that are not instrumented automatically. The consolidated specs are updated through the deltas of this change.
- Gate everything behind the existing `DTWIZ_DOTNET_OTEL` flag. No new flag and **no new subcommand**: the flow stays `dtwiz install otel` / `dtwiz setup`, with `--project`, `--dry-run` and `--yes` as for other runtimes.
- **No breaking changes** for users without the flag.

## Capabilities

### New Capabilities

- `dotnet-instrumentation-launch`: Step 4. Stopping running processes, building, launching the instrumented services, their environment and logs, start-up reporting and the outcome after launch.

### Modified Capabilities

- `dotnet-otel-instrumentation`: "Delivery in steps" (steps 1 to 4 have shipped) and the supported .NET version (.NET 10 or newer).
- `dotnet-project-detection`: test projects recognized by framework packages, mobile client apps and Aspire AppHosts are not services; the project list shows target frameworks.
- `dotnet-instrumentation-plan`: supported .NET version, strict runtime check, preview states what the launch implies, Aspire apps mean manual steps, manual steps content, outcome of executing the plan (renamed from "Outcome until launching ships"), and the walkthrough link.

## Impact

- **Flag**: `DTWIZ_DOTNET_OTEL` / `--dotnet-otel` (existing).
- **Code (in follow-up implementation)**:
  - `pkg/installer/otel/dotnet/`: process listing keeps the parent process ID so supervisors can be found, a build runner behind the command-runner seam, log location;
  - `pkg/installer/otel/dotnet_plan.go` and new files in the same package for stopping, building, launching and the service environment; the plan's `Execute` and `PrintPlanSteps` change;
  - existing seams and helpers are reused: `stopProcesses`, `StartManagedProcess`, `PrintProcessSummary`.
- **Dependencies**: none new (the .NET SDK is already a prerequisite).
- **Docs**: `CHANGELOG.md` `[Unreleased]` entry when implemented.
- **Rollback**: the flag stays off by default. A service that dtwiz started can be stopped like any process; the only machine changes are the stopped processes, build output of the user's project and log files in the dtwiz-owned directory. Step 5 adds uninstall.
- **Known limitations (see design.md)**: services start with dtwiz's environment, not the previous process's, and without `launchSettings.json`; launching every supported service can start services the user had not run, and services that rely on a per-process `PORT` can collide.
- **Follow-ups**: step 5 (uninstall, which must stop or warn about instrumented services that are still running before it removes the instrumentation directory), IIS, Windows services and .NET Framework.
