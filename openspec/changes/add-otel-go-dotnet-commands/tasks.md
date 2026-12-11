# Tasks

Package layout: the shared entry point and its two wrappers go into a new
`pkg/installer/otel/standalone_runtime.go` (design D1); command wiring stays in `cmd/install.go`; telemetry
codes stay in `pkg/selfmonitoring/useragent_mappers.go`. The existing `InstallOtelPython`, `InstallOtelNode`
and `InstallOtelJava` are not moved or reshaped.

Scope: `install otel-go`, `install otel-dotnet`, and the missing watch after `install otel-node`. Left to a
later change: moving the three existing standalone commands onto the plan path, and updating `test/e2e/` to
the new commands (design non-goals).

Test conventions: Arrange / Act / Assert, naming and stubbing as in `docs/contributing/testing.md`. Tests
for a production file live in its `_test.go` neighbour. Stub `createRuntimePlanFn`, the confirmation prompt
and the collector helpers instead of running real builds or launches.

## 1. Telemetry codes (no visible behavior change)

- [x] 1.1 Map `otel-go` to `otlg` and `otel-dotnet` to `otld` in `pkg/selfmonitoring/useragent_mappers.go`
  (design D5; spec - self-monitoring "Go and .NET subcommand abbreviations", "Existing abbreviations
  unchanged"); verify in `pkg/selfmonitoring/useragent_mappers_test.go`: `otel-go` returns `otlg`,
  `otel-dotnet` returns `otld`, `otel-python`, `otel-node`, `otel-java` and `otel-collector` still return
  `otlp`, `otln`, `otlj`, `otlc`, and an unmapped name passes through unchanged.

## 2. Node.js starts the ingest watch

- [x] 2.1 Call `installer.WatchIngestWithEvent(...)` in `installOtelNodeCmd` in `cmd/install.go` when the
  install succeeded and `!installDryRun`, matching `installOtelPythonCmd` (design D4; spec - ingest-watch
  "Watch starts after a successful Node.js install", "No watch after a dry run", "No watch after a failure");
  verify in `cmd/install_test.go` with a stubbed installer and watch: success starts the watch once, dry
  run does not, an error does not, `ErrInstallCancelled` returns nil without a watch.

## 3. Shared standalone runtime installer

- [x] 3.1 Add `standaloneRuntime` and `installStandaloneRuntime` in
  `pkg/installer/otel/standalone_runtime.go`: resolve the project, read the port with
  `otlpHTTPPortFromConfig(findExistingCollectorConfig())`, build the plan with `createRuntimePlanFn`, print
  `PrintPlanSteps()`, honor dry-run, confirm with `installer.ConfirmProceed`, run `Execute()`, then
  `warnIfCollectorUnreachable` (design D1, D3; spec - otel-collector-install "Standalone Go and .NET commands
  share the plan, confirmation and dry-run flow"); verify in
  `pkg/installer/otel/standalone_runtime_test.go`: dry run prints the preview and never calls `Execute`,
  declined confirmation returns `ErrInstallCancelled` without `Execute`, `--yes` (`AutoConfirm`) skips the
  prompt, a nil plan returns an error, and the endpoint passed to the plan uses the port from a config file
  with port 4320.
- [x] 3.2 Implement project resolution in the same file (design D2; spec - otel-collector-install "Standalone
  Go and .NET commands select a project of their own runtime", project-flag "--project path does not
  exist"); verify in `standalone_runtime_test.go`: a missing `--project` path returns
  `project path not found: <path>`, a Node.js directory passed to the Go runtime returns
  `could not detect Go project at path: <path>`, a scan with no match prints `no .NET projects detected`
  and returns an error, a scan listing mixed runtimes offers only the requested runtime, a skipped selection
  returns `ErrInstallCancelled`.
- [x] 3.3 Confirm that the collector is never touched: no call to the collector install, stop or config
  write helpers on this path (spec - otel-collector-install "Collector is left untouched", "No collector
  config found, fallback to 4318"); verify in `standalone_runtime_test.go` with the collector helpers stubbed
  to fail the test if called, and a unit case for no config on disk resolving to port 4318.
- [x] 3.4 Add `InstallOtelGo` and `InstallOtelDotnet` as thin wrappers over `installStandaloneRuntime`,
  each taking `serviceName` (design D1); verify in `standalone_runtime_test.go` that each passes its own
  runtime name, detect function and `serviceName`, and run `GOOS=windows go vet ./pkg/installer/otel/...` for
  the cross-platform build.
- [x] 3.5 Record `serviceName` in the plan's base environment the way `InstallOtelPython` does: set
  `OTEL_SERVICE_NAME` in the Go plan's `EnvVars` and in the .NET plan's `EnvVars` only when non-empty, and
  leave the per-service names untouched (design D7; spec - otel-collector-install "Service name flag is
  accepted and launched services keep their derived names"); verify in `standalone_runtime_test.go`: a
  one-service Go plan and a three-service Go plan both run with `--service-name checkout` without error and
  every service keeps its derived name, a .NET plan does the same, an empty value leaves the plan unchanged,
  and the Go manual-steps environment shows `OTEL_SERVICE_NAME=checkout`. Name the test cases so a later
  change that makes the flag effective has to update them deliberately.

## 4. Command wiring and docs

- [x] 4.1 Add `installOtelGoCmd` and `installOtelDotnetCmd` in `cmd/install.go` with `Args: cobra.NoArgs`,
  `--project` and `--service-name` registered on each (both passed through to the installer), the standard
  credential and self-monitoring handling,
  `ErrInstallCancelled` treated as a clean exit, and `WatchIngestWithEvent` after a real run (design D4;
  spec - project-flag "--project provided to install otel-go", "--project provided to install otel-dotnet",
  spec - ingest-watch "Watch starts after a successful Go install", "Watch starts after a successful .NET
  install", "No watch after a declined install"); verify in `cmd/install_test.go`: both commands are
  registered under `install`, `--project` and `--service-name` exist on both, `install otel` has no
  `--service-name` (unknown-flag error), both appear in the cancelled-subcommands guard list, and the handlers follow the same watch and cancel cases as
  task 2.1.
- [x] 4.2 Cover the two commands in `cmd/selfmonitoring_test.go` where the existing standalone commands are
  covered; verify the install events carry `otlg` and `otld` in the subcommand field (spec - self-monitoring
  "Go and .NET subcommand abbreviations").
- [x] 4.3 Document the commands: add `dtwiz install otel-go` and `dtwiz install otel-dotnet` rows to the
  command table in `README.md`, extend the `--project` sentence there, note in the same row that on these
  two commands `--service-name` does not rename launched services (same as `otel-python`), add them to the table in
  `skills/dtwiz/SKILL.md`, and add an `Added` entry (new commands) and a `Fixed` entry (Node.js watch) under
  `[Unreleased]` in `CHANGELOG.md`; verify `dtwiz install otel-go --help` and `otel-dotnet --help` print the
  documented flags, and run `make markdownlint` on the changed files.

## 5. Integration

- [x] 5.1 Run `make test`, `make lint`, `make markdownlint` and `GOOS=windows go vet ./...`; verify all
  pass, or record the exact failure and why it is not part of this change.
- [x] 5.2 Run `openspec validate add-otel-go-dotnet-commands --strict`; verify it reports no errors.
- [ ] 5.3 Manual run on a machine with a collector installed, recording any gaps: `dtwiz install otel-go
  --project <go-project> --dry-run`, then without `--dry-run`; `dtwiz install otel-dotnet --project
  <dotnet-project> --dry-run`, then without `--dry-run`; `dtwiz install otel-go --project
  <go-project> --service-name checkout` and check the command succeeds and the service keeps its derived
  name; `dtwiz install otel-node --project
  <node-project>` and check the watch starts; `dtwiz install otel-go --project <node-project>` and check
  the `could not detect Go project at path` error; stop the collector and check the unreachable warning.

## Workflow follow-up

- Archive `remove-dotnet-otel-flag` first: `otel-dotnet` must not be gated by `DTWIZ_DOTNET_OTEL` (design D6).
- Archive this change after review, then verify the archived specs.
- Follow-up change: move `test/e2e/otel_test.go` and `test/e2e/otel_dotnet_test.go` onto the command
  entrypoints and add a Go case.
