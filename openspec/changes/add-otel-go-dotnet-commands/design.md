# Design

## Context

See proposal.md for motivation. Current state:

- `cmd/install.go` registers `otel`, `otel-collector`, `otel-python`, `otel-node` and `otel-java`. The
  standalone handlers call `otel.InstallOtelPython`, `InstallOtelNode` and `InstallOtelJava`, which read the
  OTLP port with `otlpHTTPPortFromConfig(findExistingCollectorConfig())` (default `4318`) and end with
  `warnIfCollectorUnreachable(endpoint)`. They never touch the collector.
- `installOtelNodeCmd` in `cmd/install.go` returns without `WatchIngestWithEvent`; the Python and Java
  handlers call it when `!installDryRun`.
- Go and .NET are instrumented only through `InstallOtelCollectorWithProject` in `pkg/installer/otel/otel.go`,
  via `createRuntimePlan`, which returns a `*GoInstrumentationPlan` or `*DotnetInstrumentationPlan`. Both
  implement `Runtime()`, `PrintPlanSteps()` and `Execute()`. Their prerequisites (`go`, `otelc`, the .NET SDK)
  are checked inside the plans, not in a `validate...Prerequisites` function.
- Service names: `GoService.Name` (`golang_entrypoints.go`) drives `OTEL_SERVICE_NAME`, the binary name
  and the log file name of each launched Go service. `DotnetServicePlan.ServiceName` (`dotnet_plan.go`)
  drives the .NET service's `OTEL_SERVICE_NAME`; the plan-level .NET environment has none.
- `InstallOtelPython` and `InstallOtelNode` accept `--service-name`, put it in the base environment and then
  overwrite it per entrypoint at launch, so a real run ignores it. `InstallOtelJava` applies it for a single
  selected entrypoint.
- Project discovery is available as `detectGoRuntimeProjects`, `detectDotNetRuntimeProjects`,
  `inferRuntimeFromPath` and `promptProjectSelection`.

## Goals / Non-Goals

**Goals:**

- `install otel-go` and `install otel-dotnet` behave like the existing standalone commands from the user's
  point of view: same flags, same collector handling, same confirmation, dry-run and cancel semantics.
- One shared code path for both new commands, so a further runtime would cost a wrapper only.

**Non-Goals:**

- Moving `otel-python`, `otel-node` and `otel-java` onto the plan path. They keep their own `InstallOtelX`
  functions; unifying them is a separate refactor and would mix moved code with behavior changes.
- Making `--service-name` change the name of launched services, for Go, .NET, Python and Node.js. One
  follow-up change covers all runtimes (see D7), so behavior is fixed in one place.
- A `--service-name` flag on `install otel`. It scans and instruments whichever projects the user picks, so
  a single name has no meaning there.
- A `--skip-collector` flag on `install otel`. The per-language commands already are the instrument-only path.
- Reworking `uninstall otel`. It already cleans up Go and .NET (`uninstall_go.go`, `uninstall_dotnet.go`).
- Updating the end-to-end tests in `test/e2e/`. Follow-up change, after the commands land.

## Decisions

### D1. One shared standalone entry point on the plan path

New file `pkg/installer/otel/standalone_runtime.go`:

```go
// installStandaloneRuntime instruments one project of a single runtime against
// the existing collector. It never installs, replaces or stops a collector.
func installStandaloneRuntime(rt standaloneRuntime, envURL, token, platformToken, projectPath, serviceName string, dryRun bool) error

func InstallOtelGo(envURL, token, platformToken, projectPath, serviceName string, dryRun bool) error
func InstallOtelDotnet(envURL, token, platformToken, projectPath, serviceName string, dryRun bool) error
```

`standaloneRuntime` carries the runtime name (`"Go"`, `dotNetRuntimeName`), its detect function and its
process matcher. The flow is: resolve the project, read the port from the existing config, build the plan
with `createRuntimePlanFn`, record `serviceName` in the plan's base environment (D7), print `plan.PrintPlanSteps()`, honor
`--dry-run`, confirm, `plan.Execute()`, then `warnIfCollectorUnreachable`. An empty `serviceName` means no
override.

*Alternative:* write `InstallOtelGo` and `InstallOtelDotnet` as copies of `InstallOtelJava` (rejected because
the Go and .NET plans already own build, launch and manual-step logic, and copying the bespoke Java shape
would duplicate it).

*Alternative:* add `--only-runtime` to `install otel` (rejected: it leaves the per-language command set
inconsistent, which is what the product decision was meant to fix).

### D2. Project resolution matches the existing standalone commands

- With `--project <path>`: a missing path fails with `project path not found: <path>`; a path whose detected
  runtime differs fails with `could not detect <runtime> project at path: <path>`; running processes are
  matched to the project as `InstallOtelCollectorWithProject` does today.
- Without `--project`: scan `defaultScanRoots()` with the runtime's detect function. No project prints a
  status line `no <runtime> projects detected` and returns an error, as `InstallOtelJava` does. Otherwise the
  user picks with `promptProjectSelection`; skipping returns `installer.ErrInstallCancelled`.

*Alternative:* reuse `selectProject`, which also offers the manual-language list (rejected because a
single-runtime command has nothing else to offer).

### D3. Collector handling is the existing standalone behavior

The endpoint is `http://127.0.0.1:<otlpHTTPPortFromConfig(findExistingCollectorConfig())>`. With no config
the port is `4318`, and `warnIfCollectorUnreachable` prints its existing warning after the run. No new
prerequisite check and no refusal to run.

*Alternative:* fail early when no collector is found (rejected: it would make the new commands behave
differently from the three existing ones).

### D4. The ingest watch starts after a real run, for the two new commands and for Node.js

The handlers call `installer.WatchIngestWithEvent(...)` when `!installDryRun` and no error, exactly like
`installOtelPythonCmd`. `installOtelNodeCmd` gains the same call. `ErrInstallCancelled` stays a clean exit
without a watch.

*Alternative:* leave Node.js as is (rejected: it is an inconsistency with Python and Java, and the product
decision was to fix it).

### D5. Telemetry codes

`pkg/selfmonitoring/useragent_mappers.go` maps `otel-go` to `otlg` and `otel-dotnet` to `otld`. Both are
unused today (existing: `otlp`, `otln`, `otlj`, `otlc`).

*Alternative:* leave them unmapped (rejected: unmapped names are truncated to fit the header, which makes
the events hard to tell apart).

### D6. Coordination with in-flight changes

`add-analyze-projects-command` and `oauth-login` are open. The first also edits
`pkg/installer/otel/otel.go` and `cmd/install.go`; this change touches `cmd/install.go` (new commands, one
watch call) and adds a file, but does not edit `otel.go` except to reuse its helpers. Whichever change lands
second resolves any conflict in `cmd/install.go`. `remove-dotnet-otel-flag` is complete and only needs
archiving; its removal of the `DotNetOtel` flag is a precondition, because `otel-dotnet` must not be gated.

### D7. `--service-name` follows the `otel-python` pattern, including its limitation

`InstallOtelGo` and `InstallOtelDotnet` take `serviceName` and treat it as `InstallOtelPython` does: it is
recorded in the plan's base environment (`plan.EnvVars["OTEL_SERVICE_NAME"]`, set only when non-empty), and
each service launched by the plan keeps the name derived from its own entrypoint. For Go that is the
`LaunchServiceEnv(..., s.Name)` call in `launchServices`; for .NET it is `LaunchServiceEnv(..., s.ServiceName)`
in `dotnet_launch.go`. Both overwrite the base value, exactly as `python.go:249` and `nodejs.go:458` do. The
value reaches the user only where the plan prints its base environment, which is the Go manual steps
(`printManualSteps`); the .NET manual environment (`dotnetManualEnv`) deliberately carries no service name.

The flag never fails the command, whatever the number of services, and `install otel` does not get the flag.

This is a known limitation, not a feature: the value has no effect on launched services. `install otel-python`
and `install otel-node` have the same limitation (`--service-name` is overwritten per entrypoint; `otel-java`
applies it for a single selected entrypoint). Making `--service-name` effective for all of them, for example
by applying it only to a single-service project and rejecting it for several, is a separate follow-up change.
The spec records the limitation and says it is replaced when that change lands.

*Alternative:* apply the override to a single-service plan and reject it for several (rejected for this change
by decision: it would make Go and .NET behave differently from Python and Node.js, and the right fix is one
change that covers all runtimes; the design for it was worked out here: normalize the value with
`environment.NormalizeServiceName`, rename the one `GoService` and recompute `BinPath`, set the one
instrumented `DotnetServicePlan.ServiceName`, and fail before the prompt with
`--service-name can only be used with a single-service project (found <n> services)`).

*Alternative:* do not offer the flag on the new commands (rejected by decision: users move between the
`otel-*` commands and expect the same flags).

## Risks / Trade-offs

- [Go and .NET plans were written for the combined flow and may assume the collector was just started] →
  Read both `Execute` paths during implementation and cover the standalone case with a unit test per runtime
  that stubs `createRuntimePlanFn`.
- [Two shapes of standalone command coexist (bespoke for Python/Node/Java, plan-based for Go/.NET)] →
  Accepted. Unifying them is a separate refactor; this change keeps moved code and behavior changes apart.
- [`--service-name` is accepted but has no effect on launched services, which can mislead users] → Accepted,
  by decision, for consistency with `otel-python` and `otel-node`. The spec states the limitation, the
  README row for the two commands says the launched name comes from the entrypoint, and a follow-up change
  fixes the flag for all runtimes. `standalone_runtime_test.go` pins the current behavior so the follow-up
  has to change it deliberately.
- [No collector found yields a warning, not an error] → Accepted: it matches the three existing commands.

## Migration Plan

Additive, no migration. Rollback is reverting the change; the new commands and the Node.js watch have no
persisted state.

## Open Questions

None blocking.
