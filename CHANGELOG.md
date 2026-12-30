# Changelog

All notable changes to this project will be documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.0.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]

### Added

- Self-monitoring: `failed` events now carry `error.message`, the failure message, so you can see why a setup or install failed in your environment. Dynatrace tokens and `Bearer`, `Api-Token`, `token=`, `password=` and similar values are redacted and the home directory is shortened to `~`.
- With the `oauth-login` flag, commands use dtwiz's platform token when neither `--platform-token` nor `DT_PLATFORM_TOKEN` is set, creating it if needed. Without `--environment` or `DT_ENVIRONMENT`, they use dtctl's current context when dtwiz is logged in to it. `dtwiz status` shows which credential is in use.
- `dtwiz analyze projects` lists the projects `dtwiz install otel` can instrument, without credentials and without prompting, so scripts and AI agents no longer have to start `setup` or `install otel` and abort at the selection. It scans the working directory (or `--dir <path>`) only, `--runtime java,go` limits the listing to the given runtimes (`python`, `java`, `nodejs`, `go`, `dotnet`; exact match), and projects whose toolchain is missing are listed with the reason. `--json` prints one document with the scanned root, runtime availability and, per project, its path, runtime and status; `dtwiz install otel --project <path> --runtime <runtime>` accepts the path and runtime unchanged.
- `dtwiz install otel --project <path> --runtime <id>` selects the runtime of the project directory instead of inferring it, for directories that hold projects of more than one runtime (for example `package.json` and `requirements.txt` side by side). It takes one of `python`, `java`, `nodejs`, `go`, `dotnet` (exact match), requires `--project`, and fails before credentials are checked when the directory has no project markers for that runtime. Self-monitoring reports a rejected `--runtime` or `--project` value as `config_error`.

### Changed

- `dtwiz install otel`: the progress notice shown while scanning very large directory trees is now written to stderr.

## [1.19.0] - 2026-12-21

### Added

- `oauth-login` feature flag (`--oauth-login` or `DTWIZ_OAUTH_LOGIN=true`, off by default) gating `dtwiz auth login`, `auth logout` and `auth status`: a browser login with dtwiz's own OAuth client. The session is kept in dtwiz's config, with the refresh token in the OS keyring, or in a file only the user can read with `DTWIZ_TOKEN_STORAGE=file`. dtctl's config is read only to suggest the environment.
- With the `oauth-login` flag, `dtwiz auth login` also creates dtwiz's platform token, as the QuickStart app does: a service user with the DtWiz Ingestion User policy and a token with the README's scope list, stored next to the session. Commands don't use it yet.
- `dtwiz install otel-go` and `dtwiz install otel-dotnet` instrument a Go or .NET project against the existing OTel Collector, without installing or restarting it. Like the other `otel-<language>` commands they accept `--project`, `--service-name`, `--dry-run` and `--yes`.
- Self-monitoring: failures that no error category recognises are now reported as `unknown_error` instead of `install_failed`, so they can be told apart from failed install steps.

### Changed

- The project prompt of `dtwiz install otel` and `dtwiz setup` lists C++, Elixir, Erlang, PHP, Ruby and Rust with the link to each instrumentation guide, and states that dtwiz cannot instrument these languages automatically. Selecting one prints the guide link right away, so it is shown in dry runs and cancelled installs too.
- **Breaking:** `dtwiz install otel --project <path>` on a PHP, Ruby, Rust, Elixir or Erlang project prints the language's instrumentation guide and installs the OTel Collector without instrumentation, exiting with code 0. It used to fail with `could not detect runtime from project path` and exit code 1. A directory with no known project now fails with `no project found in <path>`.
- After `dtwiz setup`, `dtwiz install otel` and the standalone `dtwiz install otel-<language>` commands, the post-install watch footer repeats the guide link of the runtime (for example `Finish instrumenting your Go app`) when part of the project is left to you: Go services that are manual or have client-only instrumentation, .NET services that are skipped, Python services without framework instrumentations, Java submodules without a runnable entrypoint, and, in `setup` and `install otel`, a Python or Node.js project without an entrypoint. The link used to be shown only before the watch started, which pushed it out of view.

### Fixed

- `dtwiz install otel-node` now watches for the first ingested data after a successful install, as `otel-python` and `otel-java` do.

## [1.18.1] - 2026-12-10

### Changed

- .NET OpenTelemetry auto-instrumentation is generally available in `dtwiz install otel`, `dtwiz setup` and `dtwiz uninstall otel`, and no longer needs a flag.

### Fixed

- When `dtwiz install azure` or `install gcp` stops partway, the cleanup hint for the Dynatrace connection now reads `dtctl delete <azure|gcp> connection "<name>"`. It suggested a `--name` flag that `dtctl` does not have, so the printed command failed.

## [1.18.0] - 2026-12-09

### Added

- `dtwiz analyze` lists .NET among the detected runtimes.
- `dtwiz uninstall gcp --dynatrace-only` removes only the Dynatrace connection and monitoring configuration, without `gcloud`, for a project that was deleted or is no longer accessible. The preview lists the GCP service accounts that stay behind. The uninstall guidance boxes point to it.
- With the `dotnet-otel` flag on, selecting a .NET project in `dtwiz install otel` shows a plan (per-service framework and runtime prerequisite check) and, after confirmation, installs the latest OpenTelemetry .NET automatic instrumentation release (an existing installation is used as it is), verifies it against the release checksum (and the release attestation when the GitHub CLI is signed in) and installs it into `~/.opentelemetry/dotnet`. Target framework and self-contained settings are also read from the applicable `Directory.Build.props`. Services targeting a runtime older than .NET 10 are not instrumented automatically, because the current release does not attach to them; the Dynatrace .NET walkthrough follows for those.
- With the `dotnet-otel` flag on, `dtwiz install otel` now also stops the project's running .NET processes (including a `dotnet watch` or `dotnet run` parent), builds services that need it, and launches every supported service with the OpenTelemetry .NET instrumentation active. Services start with dtwiz's environment (without Dynatrace credentials) and without `launchSettings.json` apart from the listen address; their output goes to `~/.opentelemetry/dotnet-logs/`. The project list shows each project's target frameworks, and the preview states that every listed service is launched.
- With the `dotnet-otel` flag on, `dtwiz uninstall otel` removes what dtwiz added for .NET: the instrumentation (`~/.opentelemetry/dotnet`), the service logs (`~/.opentelemetry/dotnet-logs`) and the record of launched services, and stops the services dtwiz launched. A process is stopped only when its PID and start time match what dtwiz recorded at launch, so a process you started yourself, even from the same library, is never touched. The preview lists everything, and your projects (`bin/`, `obj/`) are left alone. Services launched by an earlier build are not recorded and must be stopped manually.

### Changed

- `dtwiz install gcp`, `update gcp` and `uninstall gcp` show an info box instead of a one-line error when `gcloud` has no active account or project. The box names the logged-in account and lists the commands to fix it (`gcloud auth login`, or `gcloud projects list` and `gcloud config set project <PROJECT_ID>`) followed by the command to re-run. The command exits non-zero and is reported to self-monitoring as `config_error`.
- `dtwiz uninstall gcp` no longer runs without an active `gcloud` account and project. Previously it removed only the Dynatrace resources and silently left the GCP service account and its Viewer binding in place; now it removes nothing and explains how to select the project.
- `dtwiz install gcp`, `update gcp` and `uninstall gcp` treat `gcloud` as logged in only when the active account has stored credentials (`gcloud auth list`), the same check `dtwiz setup` uses. An account that is configured but was never logged in now shows the `gcloud auth login` guidance instead of failing at the first step.
- `dtwiz setup` shows `` `gcloud projects list`, then `gcloud config set project <PROJECT_ID>` `` as the GCP unlock hint when you are signed in to `gcloud` without a project.

### Fixed

- `dtwiz setup` and `dtwiz analyze` no longer report a logged-out `gcloud` as signed in. A `gcloud` warning was read as the account name, so `setup` suggested selecting a project instead of `gcloud auth login`; and a logged-out user with a project configured was offered GCP setup. GCP now counts as available only with an active account and project.
- With the `dotnet-otel` flag on, `dtwiz install otel` finds the built library of .NET services in the artifacts output layout (`UseArtifactsOutput`) and by asking MSBuild, and reports a build that leaves no library instead of launching a missing file. xUnit v3/MSTest/NUnit/TUnit test projects, MAUI and mobile apps, and Aspire AppHost projects are no longer treated as services. Launched services each get their own listen address (the HTTP address of their `launchSettings.json` profile, or a free port when it is taken or missing) instead of all binding port 5000. For an Aspire app the services are not launched one by one; the manual steps say to start the AppHost with the instrumentation environment.

## [1.17.0] - 2026-11-30

### Added

- `dotnet-otel` feature flag (`--dotnet-otel` or `DTWIZ_DOTNET_OTEL=true`, off by default) gating upcoming .NET OpenTelemetry auto-instrumentation support.
- Windows SmartScreen guidance (`docs/troubleshooting/windows-smartscreen-guidance.md`, linked from the README) explains how to check the Dynatrace LLC signature before running the binary.

### Changed

- Release: the Windows `dtwiz` binaries are now Authenticode-signed by Dynatrace, and the zips and `checksums.txt` cover the signed files. Snapshot and fork builds stay unsigned.

## [1.16.0] - 2026-11-18

### Added

- `dtwiz install oneagent --host-property KEY[=VALUE]` (repeatable) assigns custom host properties through the installer's `--set-host-property`, behind the `oneagent-host-properties` feature flag (`--oneagent-host-properties` or `DTWIZ_ONEAGENT_HOST_PROPERTIES=true`).

### Changed

- Self-monitoring: OneAgent install failures are now classified by cause. A 401/403 from the installer APIs is reported as an authentication error (`insufficient_permissions` for 403) with a hint to add the `InstallerDownload` scope or pass a `dt0c01.*` token with `--access-token`; unreachable tenant or root CA (`ca.dynatrace.com`) is reported as a network error instead of `install_failed`. A missing or invalid menu selection in `dtwiz setup` is reported as `config_error`.
- Internal: dependency bumps (`spf13/pflag` 1.1.0, `golang.org/x/mod` 0.43.0, `golang.org/x/sys` 0.50.0, `golang.org/x/term` 0.48.0); preview cleanup once the branch is deleted; CODEOWNERS updated.

## [1.15.0] - 2026-11-16

### Added

- AI-agent onboarding: `skills/dtwiz/ONBOARDING.md` has a paste-ready prompt and step-by-step agent instructions so Claude, Cursor or any coding agent can connect this machine and its apps, Kubernetes clusters and AWS, Azure or GCP accounts to Dynatrace with dtwiz, setting up only what the user chooses, while the platform token never enters the chat.
- `install.sh --yes`/`-y` and `install.ps1 -Yes`/`-y` skip the install confirmation for unattended installs (CI, AI agents). The install preview is still printed.
- `dtwiz watch --exit-on-data` stops the watch after the first data arrives, or at the 10-minute timeout without asking whether to continue, so scripts and AI agents get a quick answer. The watch after an install is unchanged.

### Changed

- `install gcp`: removed the Preview subscription notice; a missing Dynatrace GCP principal now fails with an error instead of exiting as cancelled.
- `install.ps1` no longer accepts the install directory positionally; use `-InstallDir <dir>`.
- The `dtwiz` skill (`skills/dtwiz/SKILL.md`) now matches the CLI (Windows install, platform-token auth, Kubernetes, AWS, Docker and update details, `--yes`, `watch`) and drops the internal URL-family and token-type tables.
- `dtwiz install otel`: Go projects are instrumented without source changes. dtwiz installs the latest `otelc` into its own tool directory (`~/.opentelemetry/go/bin`), builds each `package main` service into `<module>/.otel/go/bin/`, restores `go.mod`/`go.sum` afterwards, and launches the services against the local collector. Per service it falls back to client-only instrumentation (outgoing HTTP calls) and then to manual steps; Go workspaces (`go.work`) and modules that already configure the OpenTelemetry SDK are handled with manual steps or skipped. `dtwiz uninstall otel` stops the launched services and removes the generated files and dtwiz's own `otelc`.
- Internal: Dynatrace `dtctl` SDK bumped from 0.43.0 to 0.45.0 and Go toolchain to 1.26.10; new tests are required to follow the Arrange / Act / Assert structure; stale `cmd` test expectations repaired and machine-dependent OTel tests isolated; self-monitoring event documentation added under `docs/self-monitoring/`; OpenSpec changes planned for Go OTel instrumentation and OneAgent host properties.

## [1.14.0] - 2026-11-02

### Added

- `dtwiz install otel` (experimental): detects the Real User Monitoring options for the selected project folder and shows them in the install preview, either as auto-inject (listing the files the RUM tag can be injected into) or as manual (naming the file to add the tag to and why auto-injection isn't possible). Detection recognizes common JS frameworks, including Nuxt.js.

### Fixed

- Token validation now calls `query:verify` instead of running a Grail read on `dt.system.events`, so a least-privilege platform token without the `storage:system:read` scope is no longer rejected as having insufficient permissions. Invalid tokens are still rejected.
- Install script self-monitoring: `install.sh` and `install.ps1` now resolve the event ingest URL the same way the binary does (production `.apps.dynatrace.com` maps to `.live.dynatrace.com`; dev and sprint environments only drop `.apps.`).

### Changed

- Self-monitoring: the `ist` event now only reports what the install did (feature outcomes and install time). It no longer carries `error` or error attributes, and it is only sent when install work started, so dry-runs, declined confirmations, and failures before the confirmation send no `ist`. The install error is reported on the `failed` or `cancelled` event of the same run, for both `dtwiz install <method>` and `dtwiz setup`.
- Self-monitoring: `dtwiz install <method>` now ends every run that reaches the installer with exactly one `completed`, `failed`, or `cancelled` event, like `setup`, `update`, and `uninstall`.
- Internal: Makefile cleanup, `markdownlint-cli` image tag updated with the resulting doc fixes, and the debug launch configuration now prompts for the directory to run the binary in.

## [1.13.0] - 2026-10-19

### Added

- Self-monitoring for the install scripts: when `DT_ENVIRONMENT` is set, `install.sh` and `install.ps1` send a `dtwiz install script` event when they start and when the install completes, fails, or is cancelled. Failed events carry a reason (e.g. `download_failed`, `move_failed`), and events carry the resolved version once known plus the requested channel and tag.

### Fixed

- `install.sh` no longer reports success when moving the binary into place fails (e.g. a refused `sudo` password), reports a failed download as such instead of as a missing binary, and stops with an error when the latest version cannot be determined instead of trying to download version `latest`.
- `install.ps1` stops with a clear message pointing to `install.sh` when run in PowerShell on Linux or macOS, and no longer accepts a failed latest-version lookup as version `latest`.
- `install.ps1`: resolving the latest release now works the same in Windows PowerShell 5.1 and PowerShell 7+. The script follows GitHub's `/releases/latest` redirect and reads the final URL, instead of disabling redirects and reading the `Location` header, which behaves differently between the two versions.

### Changed

- Internal: `dtctl/sdk` bumped from 0.42.0 to 0.43.0 and `golang.org/x/term` from 0.46.0 to 0.47.0.

## [1.12.0] - 2026-10-14

### Added

- Self-monitoring: the `ist` event now reports the real outcome of each feature an install tries to enable: OTel collector config written, Host Monitoring, and the reserved RUM, Synthetic Monitoring and RDS extensions. Each is `succeeded`, `failed` or `not_tried` in the event body (`install.otel_config_written`, `install.host_monitoring`, `install.rum`, `install.synthetic_monitoring`, `install.rds_extensions`), and the `User-Agent` carries them as one positional character per feature in `f=` (`1` succeeded, `0` failed, `-` not tried, e.g. `f=11---`). Positions are add-only. `dtwiz setup` now sends the same outcomes and install time as `dtwiz install <method>`.
- `dtwiz version` now also prints the build commit and build date, mirroring `dtctl version`.

### Fixed

- `dtwiz watch`: the Services, Cloud, and Kubernetes sections could show entities that existed long before dtwiz started, because Smartscape's `from:` argument matches any node whose lifetime _overlaps_ the queried window rather than one first discovered within it. Those sections' queries now additionally filter on `lifetime.start`, so only entities created on or after the watch's start time are shown. Hosts are exempt — a host entity commonly predates the run (e.g. already monitored via another agent, or a prior dtwiz session on the same machine), and filtering it out would hide a host genuinely receiving new data from this install. Instead, once the Hosts section first returns data, that poll's timestamp is recorded as an approximation of when the collector started, and both the Hosts query and its deep link narrow to that timestamp instead of dtwiz's own start time.
- Self-monitoring: install time no longer includes the post-install watch for `install aws`, `azure` and `gcp` (and setup's Azure and GCP updates), and no longer loses work done before a later prompt such as the Python "recreate virtualenv?" question. Installs without a confirmation prompt (OneAgent, Docker) now report an install time too, and AWS ends when both the CloudFormation deploy and the Lambda instrumentation have finished.
- Error messages no longer show a duplicated cross mark.

### Changed

- `dtwiz watch` deep links (Services, Hosts, Cloud, Kubernetes, Relationships, Logs, Requests, Exceptions, and QuickStart) now open scoped from when the watch started through "now", instead of falling back to each target app's own default lookback window, which could miss data ingested before the link is opened. Most apps take this as a `tf=<from>;now` query param; the smartscape app (Relationships) instead reads a `#from=...&to=now` hash fragment, and the logs app reads a JSON object (`version`, `dt.timeframe`) encoded into the hash fragment — both accept the same absolute timestamp or DQL relative expression (e.g. `now()-2h`) dtwiz already uses for its DQL queries.
- **Self-monitoring (breaking for queries):** the `ist` event properties shipped in 1.10.0 are replaced. `install.duration_s` (whole seconds) becomes `install.duration_ms` (milliseconds), and `d=` in the `User-Agent` carries whole seconds, capped at 9999. `install.host_monitoring_enabled` becomes `install.host_monitoring` (only `succeeded` means enabled; it is now the actual result, not a fixed per-method value, and OneAgent and Docker report it too). `install.otel_pipelines` is removed; use `install.otel_config_written`. The new properties are present only when install work started, so dry-runs and declined installs carry none.
- `install kubernetes`: the generated DynaKube no longer enables the `extensions.prometheus` block.
- `dtwiz watch` now validates the platform token against the environment before polling and exits with a clear error when it is rejected.
- Internal: authentication headers, HTTP client, URL normalization and suggestions now reuse the `dtctl` SDK; `dtctl/sdk` bumped from 0.38.0 to 0.42.0 and `golang.org/x/sys` from 0.48.0 to 0.49.0.

## [1.11.0] - 2026-10-05

### Added

- Self-monitoring: `dtwiz setup` now reports the recommendation menu itself, emitting one `rpr` (`recommendations_presented`) event per actionable option shown. This gives the funnel a denominator: presented against selected can be read as a per-method conversion rate rather than a bare selection count, showing which options are offered often but rarely chosen. All events from a run share an `executionId`, so a session's presented set correlates directly with what it selected.
- Self-monitoring: the `analyze` step of `dtwiz setup` now records detected cloud provider(s) (`aws`, `azure`, `gcp`) and Kubernetes distribution, so the funnel can be broken down by environment instead of only by command outcome. A `help` invocation event is also fired whenever a command's help text is shown, capturing discovery activity that previously left no trace.

### Fixed

- Self-monitoring: `dtwiz setup` sent two `invoked` events per run. `setup` does not override the root `PersistentPreRun` hook, so the root hook already fired the event and the additional call in the command body was redundant. Commands that do override the hook (`install`, `update`, `uninstall`) still fire it themselves, because cobra runs only the closest hook in the parent chain.

### Changed

- **Self-monitoring (breaking for queries):** watch sessions now report signal timings on a new `snapshot` step instead of `completed`. Previously a single event fired on the first poll cycle where any signal type had data, so a session where hosts appeared at 1s and services at 8s recorded only the hosts. Now one `snapshot` event is sent each time a signal type first receives data, each carrying the cumulative time-to-first-data for every type seen so far, which makes per-type ingest latency measurable. Queries reading watch timings must move from `step == "completed"` to `step == "snapshot"`, taking the last snapshot per `executionId` for a session's full tally.
- Self-monitoring: watch sessions now emit a `completed` event on every exit path, carrying no signal data. Its absence for an execution means the process ended before the session could report.
- Self-monitoring: watch signal timings are measured from session start rather than from the 10-minute continuation prompt, so signals first seen in an extended session no longer report against a reset clock. Values in the `t=` header are clamped to 999 seconds to stay inside the User-Agent capture limit; the event body carries the unclamped milliseconds.
- Self-monitoring: the `setup` selection event moved from step `rec` to `rsl` (`recommendations_selected`), and now carries the chosen method in a dedicated `option` property (`opt=` in the `User-Agent`) instead of the subcommand property `s`, which is reserved for real subcommands. Queries that read setup selections as `st=rec` with `s=<method>` need updating.

## [1.10.0] - 2026-09-29

### Changed

- Self-monitoring is now always enabled; the `DTWIZ_SELF_MONITORING_POC` feature flag and `--self-monitoring-poc` CLI flag have been removed. Every `dtwiz` command invocation sends a `CUSTOM_INFO` event to the Dynatrace Events v2 API, which lets you monitor the state of `dtwiz` executions and keep a history of them in your tenant.

### Added

- Self-monitoring: all 13 `dtwiz install <method>` subcommands now emit two events per session — `inv` on command start and `ist` on installer return. This is enabling funnel drop-off analysis, per-method pass/fail rates, and install duration tracking. The `ist` event carries `install.duration_s` (execution time excluding user think time), per-method feature flags (`install.host_monitoring_enabled`, `install.otel_pipelines`), and a classified error type. Cancellations emit `ist` with `error=user_cancelled` so drop-off is visible without a separate event. A `com` event is wired for all methods via the existing WatchIngest callback path.
- `install otel`: when running with `--debug`, the generated OTel Collector config now includes the `debug` exporter in all pipelines, making raw telemetry visible in the collector log for troubleshooting.

### Fixed

- Self-monitoring: the watch-completion event (`com`) now correctly sets `cmd=watch` instead of an empty string, so watch sessions are distinguishable from other events in the funnel.

## [1.9.0] - 2026-09-22

### Added

- `install otel`: cloud entity correlation for host monitoring. On AWS, Azure, and GCP, dtwiz now probes the instance metadata service (IMDS) at install time and injects the matching cloud detector (`ec2`, `azure`, or `gcp`) into the collector config. A `transform/dt-cloud-correlation` processor derives the Dynatrace cloud-correlation attribute (`aws.arn`, `azure.resource.id`, or `gcp.resource.name`) from enriched resource attributes and sets it on every host metric, enabling the `OTEL_HOST runs_on <cloud entity>` Smartscape edge.
- Self-monitoring (`DTWIZ_SELF_MONITORING_POC`): `setup` wizard is now instrumented with four events covering the full wizard flow — invocation, analysis completion, method selection, and install outcome. All events share a per-run execution ID so sessions can be correlated and step durations measured. The watch completion event is also fired after post-install watch sessions triggered from `setup`.
- Self-monitoring (`DTWIZ_SELF_MONITORING_POC`): `analyze`, `recommend`, `status`, and `version` now each emit a completed event in addition to the existing invocation event, with a failure indicator when the command exits with an error.
- Self-monitoring (`DTWIZ_SELF_MONITORING_POC`): event body now includes richer fields — full OS name (`darwin`, `linux`, `windows`), full invocation mode (`debug`, `tty`, `non-tty`), and `executionId` for session correlation. Command and subcommand names are included as plain strings rather than abbreviated codes.
- Self-monitoring (`DTWIZ_SELF_MONITORING_POC`): command failures are now classified into a structured error taxonomy — `user_cancelled`, `auth_error`, `config_error`, `dependency_missing`, `network_error`, `install_failed`, or `platform_unsupported` — and carried on the event along with category-specific attributes (the missing binary name, the missing config fields, the auth failure reason). `install`, `update`, `uninstall`, and `setup` now fire a terminal `failed` or `cancelled` event at every exit path, so the dashboard can tell a successful run from a failed one and see where the drop-off happened. Auth validation, dependency checks, and platform-unsupported guards return typed errors to drive the classification; their user-facing messages are unchanged.
- Self-monitoring (`DTWIZ_SELF_MONITORING_POC`): pending events are now flushed (up to 500ms) before the process exits on every path, including errors and cancellations. Events were previously sent from detached goroutines that were killed on exit, so fast-failing commands — auth errors, missing dependencies, declined prompts — systematically lost exactly the failure signals the funnel depends on.

## [1.8.1] - 2026-09-16

### Fixed

- `install otel` / `update otel`: fixed collector installation when an existing collector is running. The binary is now downloaded after the old process is stopped to avoid Windows file-lock conflicts. Collector readiness is verified once (not twice), and port-ready failures now correctly halt installation instead of silently proceeding with a broken endpoint. Auto-instrumentation plans are now recreated after the collector starts to ensure they use the actual port the collector ended up on.

## [1.8.0] - 2026-09-10

### Added

- Self-monitoring PoC (opt-in via `DTWIZ_SELF_MONITORING_POC=true`): dtwiz now fires a `CUSTOM_INFO` event to the Dynatrace Events v2 API on every invocation. Per-invocation metadata (command, mode, OS) is encoded in event properties and dual HTTP headers (`User-Agent` and `Tab-Id`) for pipeline correlation. Strictly internal and gated; no event fires for regular users.
- `install otel`: unsupported languages (PHP, C++, .NET, Elixir, Erlang, Go, Ruby, Rust) are now individually selectable entries above `Skip`; selecting one shows a language-specific docs CTA (`dt-url.net/otel-<lang>`) in the post-install watch section

### Changed

- `install otel`: GOPATH (`~/go`) is now excluded from project scanning so the Go toolchain directory is never offered as a candidate project
- `install otel`: the macOS system process advisory is now logged at debug level only, removing noise from standard output
- `install otel`: the `Skip` entry is now shown as `[s] Skip` on its own line, separated by a blank line, without color highlighting
- `install otel`: config preview always shows only the head lines in non-debug mode, with a single truncation comment reporting the total number of hidden lines

### Fixed

- Banner: fixed off-by-one characters in the dtwiz ASCII art and removed blank lines between the Environment, docs, and permissions lines so the header renders as one compact block
- `watch`: section header links are now hidden when the terminal does not support OSC 8 hyperlinks, preventing raw URLs from breaking the watch layout; the footer CTA retains the URL fallback
- `install otel` (demo): `apt-get`/`dnf` Python install no longer fails in root containers or CI environments without `sudo`; `sudo` is now prefixed only when not already running as root, with a clear error when `sudo` is required but missing
- `install otel` / `setup`: fixed instrumented services not being retargeted to the new collector when the previous collector occupied the default ports and a new one was assigned different ports. Services whose `OTEL_EXPORTER_OTLP_ENDPOINT` pointed at a now-stopped collector on a different loopback port were incorrectly left unchanged, causing connection-refused errors and no spans on the new tenant.

## [1.7.0] - 2026-09-01

### Added

- `install otel`: an info box is now shown before project selection when detected runtimes are not supported for auto-instrumentation, pointing users to the OpenTelemetry walkthroughs docs
- `ingest watch`: a section showing detected Hosts is added to the ingest watch output

### Changed

- `setup`: the separate System Analysis block is removed; detection context (hostname, OS, project tech stack from the working directory) is now shown inline on each recommendation
- `setup`: cloud and infrastructure options not yet connected appear in a "Sign in to unlock" section with the exact command to run
- `recommend --json`: unavailable entries are now filtered from the output

### Fixed

- `install otel` / `update otel`: fixed a race condition in Grail OpenPipeline dynamic route configuration that could produce incorrect route state
- `display.PrintInfoBox`: border alignment is now correct when a box line contains an OSC 8 hyperlink; padding is measured by visible width instead of raw rune count

## [1.6.0] - 2026-08-27

### Changed

- `setup`, `analyze`, `status`: system analysis now labels the platform line `This host:` instead of `Platform:`, removing the collision with `Platform Token:` in `status` output
- `setup`, `analyze`, `status`: the OneAgent line now appears directly below OpenTelemetry, so both monitoring-status lines sit together near the top of the analysis instead of being separated by the container and cloud lines
- `setup`, `analyze`, `status`: the `Services:` line is now labelled `Runtimes:`, matching what it actually detects — runtimes installed on PATH, not running services
- `setup`, `recommend`: the recommendation list is now introduced by `Monitor Logs, Metrics, Traces of:`, stating once what every option ingests
- `setup`, `recommend`: recommendation titles now read `This host and its services (via …)`, distinguishing the existing-collector, new-collector, and OneAgent options that previously all opened with `This machine's services`
- `install otel`: OTel host monitoring is now part of the regular install flow. Generated Dynatrace collector configs always include the host-monitoring pipelines and the `resource/add-host-group-id` processor, and the host monitoring extension plus OpenPipeline routes are reconciled without `--experimental`
- `uninstall otel`: the host-monitoring cleanup choice is now part of the regular uninstall flow; the preview always shows tenant-side cleanup and the prompt now offers `Delete all`, `Only collector`, or `Cancel`
- `update otel` (experimental): Dynatrace-managed collector configs are now regenerated from the install template instead of patching exporter settings in place, preserving the existing OTLP receiver, metrics, and health-check ports while reconciling host-monitoring settings

### Fixed

- `update otel` (experimental): when a platform token is available, tenant-side host-monitoring prerequisites are now reconciled even if the collector config is already current instead of exiting before the extension and OpenPipeline routes are checked
- `update otel` (experimental): regenerated Dynatrace collector configs now preserve the `dt.host_group.id` resource attribute used to associate telemetry with the monitored host

## [1.5.1] - 2026-08-24

### Fixed

- `install otel` (experimental): traces pipeline now includes the `resource_detection` processor when host monitoring is enabled, so spans carry the host resource attributes needed for Dynatrace to associate them with the monitored host

## [1.5.0] - 2026-08-24

### Changed

- `install oneagent`: Windows installs can now run the OneAgent installer silently, passing the quiet install options needed for unattended setup
- `install otel`: auto-instrumented Go, Java, Node.js, and Python applications now export telemetry through the local Dynatrace OTel Collector instead of sending directly to Dynatrace; standalone runtime setup warns when the collector endpoint cannot be reached
- Documentation: updated required Dynatrace token scopes, including Fleet Management public-address read access and RUM scopes needed for frontend monitoring setup

### Fixed

- `install otel` (experimental): host-monitoring journald logs now flow through the main logs pipeline, preserving the resource attributes needed for Dynatrace to associate those logs with the monitored host
- `install otel`: fixed port allocation incorrectly reporting an occupied port as free, which could cause the newly started collector to exit immediately with `exit status 1`
- `install otel` / `update otel`: post-install verification now targets the OTel Collector's actual OTLP HTTP port instead of always assuming the default, which previously caused verification to silently probe or post to the wrong port whenever the default port was unavailable and a different one was allocated
- `install otel`: clarified the message shown when a detected Node.js project uses an unsupported runtime for auto-instrumentation

## [1.4.0] - 2026-08-17

### Added

- `install otel` (experimental): Grail OpenPipeline dynamic routes are now configured during host monitoring install; routes for metrics (`system.*`, `process.*`), logs (OTLP source), and spans (OTel SDK) are created under the "OpenTelemetry Host Monitoring" pipeline so host-level telemetry is correctly classified from the start
- `uninstall otel` (experimental): prompts whether to also deactivate the OTel Host Monitoring extension and remove the associated Grail OpenPipeline routes from the tenant; offers "Delete all" (default), "Only collector", or "Cancel"; `--yes` selects "Delete all" automatically

### Changed

- `update otel` (experimental): now detects services connected to the running OTel Collector via TCP connections to its OTLP ports or by matching the Dynatrace tenant export endpoint; patches the Dynatrace endpoint and token in the existing Dynatrace collector config and shows a focused YAML diff (with auth redacted) before applying; returns cleanly with no post-update watch when the config is already current

## [1.3.0] - 2026-08-10

### Added

- `install otel` (experimental): host monitoring — the OTel Collector is now configured to scrape host-level metrics (CPU, memory, disk, network) using the `hostmetrics` receiver; the required Dynatrace host-metrics extension is activated and confirmed as active before the monitoring configuration is written

### Fixed

- `analyze` / `status`: false positive "OneAgent: running" in containers — the `systemctl` check is now guarded by the presence of `/run/systemd/system`, preventing the systemd compatibility shim (which exits 0 for any command when systemd is not the init) from being mistaken for a running OneAgent

## [1.2.0] - 2026-08-03

### Added

- `install otel`: when run from a directory outside your home tree, dtwiz now asks whether to also scan your home directory for projects (`Y` = this directory and home, `c` = this directory only, `n` = cancel). The prompt is skipped when the working directory already sits in the same lineage as home; non-interactive runs (`--yes` or a non-TTY) default to scanning both.

### Changed

- `install aws` / `uninstall aws`: AWS integration migrated to the dtctl SDK (`pkg/installer/aws/`); the bespoke `pkg/extensions` client package is removed and replaced by the shared `installer.ExtensionClient` abstraction, aligning AWS with the Azure and GCP extension-client pattern.

## [1.1.0] - 2026-07-27

### Added

- `install otel`: demo app (`schnitzel`) is now bundled as a versioned release asset (`dtwiz-examples.tar.gz`) and downloaded as a `.tar.gz` instead of a ZIP; extracted to `~/.dtwiz/examples/schnitzel` so the demo is available system-wide regardless of the working directory; dev and pre-release builds resolve to the latest stable release asset automatically
- `install otel`: Python virtual-environment prerequisite validation — checks that `python3` and `venv` are available before attempting demo setup; surfaces actionable error messages when prerequisites are missing

### Changed

- `install kubernetes`: Dynatrace Operator version pin removed — Helm now resolves the latest published chart version at install time
- `install otel` (watch): ingest watch now uses a two-phase DQL query strategy — a cheap limit-1 probe detects first data arrival, then switches to aggregated metrics queries; a 10-minute overall watch timeout is enforced to avoid indefinite blocking
- Token validation: 401 (authentication failed) and 403 (insufficient permissions) responses now produce distinct error messages for both access tokens and platform tokens

## [1.0.1] - 2026-07-21

### Fixed

- `install azure` / `update azure` / `install gcp` / `update gcp`: extension activation now polls until the extension is truly active before creating monitoring configuration; the Dynatrace hub install is asynchronous (202 Accepted), so monitoring config was sometimes created against an extension that hadn't finished activating yet
- `install azure`: fix delegation when an existing connection is found — `install azure` now correctly delegates to `update azure`

## [1.0.0] - 2026-07-20

### Fixed

- `install azure` / `install gcp`: Dynatrace extension is now installed before monitoring configuration is created; handles tenants with no extensions gracefully

## [0.2.30] - 2026-07-16

### Changed

- `install otel`: Python virtual environment stub files are now recognized during scanning, improving venv detection accuracy; runtime scan respects project boundaries more strictly to avoid false positives
- `install otel`: Java process detection improved — better handling of missing `javac` and multi-module project layouts
- `install gcp`: GCP environment detection refined for more accurate cloud identification
- Dependency bumps: `golang.org/x/sys` 0.46.0 → 0.47.0, `golang.org/x/term` 0.44.0 → 0.45.0

### Fixed

- `install azure` / `update azure`: older Azure CLI versions that return subscription data in a different format are now handled gracefully; a preflight check is added to detect and report the incompatibility clearly
- `install aws` / `install aws-lambda`: AWS endpoint URL parsing corrected to handle edge-case URL formats; hyperlinks in AWS output now render correctly on supported terminals
- `install gcp`: a preview notice is now shown when the GCP Service Account principal has not been provisioned yet, instead of silently proceeding

## [0.2.29] - 2026-07-09

### Added

- `install gcp`, `update gcp`, `uninstall gcp`: new GCP cloud integration — provisions a Workload Identity Federation pool and provider, activates the `da-gcp` extension, and creates monitoring configuration with project and feature-set selection; `update gcp` reconciles the monitoring config in place without touching auth, and `install gcp` delegates to update when a complete connection already exists
- `install gcp` / `install azure`: Azure and GCP resource types are now included in the ingest watch cloud monitoring section
- Integration tests for GCP, Azure, and Kubernetes install/update/uninstall lifecycles; e2e tests for GCP and Azure behind the `integration` build tag

### Changed

- OTel installer code reorganized into `pkg/installer/otel/` subdirectory for a cleaner package layout
- `setup`: improved wording and messaging for cloud installation flow — clearer progress indicators, better hyperlink detection, and more actionable recommendations
- Shared `ExtensionClient` abstraction extracted for Azure and GCP Dynatrace API interactions (extension activation, polling, status checks)
- Shared `retry` and `concurrent` utilities added to `pkg/installer/` for use across cloud installers
- Test helpers moved from `pkg/testutil/` to `test/helpers/`

## [0.2.28] - 2026-07-06

### Added

- `install azure`, `update azure`, `uninstall azure`: new Azure cloud integration — provisions the Service Principal / federated credential auth chain, activates the `da-azure` extension, and creates monitoring configuration with location and feature-set selection; `update azure` reconciles the monitoring config in place without touching auth, and `install azure` delegates to update when a complete connection already exists
- `install aws-lambda`: instrumented functions now get a runtime info container
- `uninstall kubernetes`: `--dry-run` support, shows the removal plan before confirmation

### Changed

- `install otel`: directory scanning now excludes the parent of the current working directory to avoid noisy/irrelevant project detections
- Kubernetes install and uninstall logic broken down into smaller, more maintainable pieces; distribution detection functions cleaned up
- Dependency bumps: `golang.org/x/net` 0.54.0 → 0.55.0, `actions/checkout` v6 → v7

## [0.2.27] - 2026-06-30

### Added

- `install kubernetes`: Helm installation on Windows now resolves the Helm binary path after installation via a PATH refresh, so the install no longer fails when Helm was just installed in the same session; Helm-related logic extracted into dedicated files (`helm_install.go`)

### Changed

- `install kubernetes` / `uninstall kubernetes`: DynaKube and EdgeConnect CRs are now uninstalled separately for more resilient cleanup
- Error handling: command usage is no longer printed to the user when an external (non-usage) error occurs; usage output is now suppressed on `install`, `update`, and `uninstall` commands

### Fixed

- `install otel`: OTel host monitoring informational banner moved from the install scripts (`install.sh`, `install.ps1`) into the OTel installer itself, so it is shown at the correct point in the flow regardless of how the tool is invoked

## [0.2.26] - 2026-06-29

### Added

- `install oneagent`: V2 installer — pre-flight OS/arch classification, existing-agent detection with update prompt, sudo availability check on Linux; dynamic endpoint resolution from the Dynatrace tenant API; streamed installer download; Linux CMS signature verification via `openssl cms -verify` (skipped on non-Linux); OS-specific command construction with sudo/UAC elevation
- `install oneagent`: new flags `--monitoring-mode`, `--no-verify-signature`, `--skip-connectivity-check`, `--connectivity-check-only`
- `uninstall oneagent`: V2 uninstall — checks agent is installed before proceeding, shows plan before confirmation, dry-run support; uses `display.PrintStatusLine` for output
- Integration tests for OneAgent V2 lifecycle (install → detect → uninstall → verify cleanup); real-tenant e2e tests behind the `integration` build tag for Linux (root) and Windows
- `install kubernetes`: DynaKube manifest is now rendered with distribution-aware settings — disables the CSI driver on GKE Autopilot and applies other per-distro adjustments
- `uninstall kubernetes`: prints the active kubectl context and detected K8s distribution before proceeding
- `setup`: "Show uninstall commands" option (`[u]`) added to the interactive menu; displays available `dtwiz uninstall` subcommands without leaving the flow
- `setup`: docs link for additional deployment options shown above the recommendation list
- `pkg/display`: `Hyperlink()` helper renders OSC 8 clickable terminal links; falls back to `text: url` on non-TTY outputs and Apple Terminal (which doesn't support right-click navigation)
- Install scripts (`install.sh`, `install.ps1`): show an informational banner about OTel host monitoring with a clickable link before prompting for confirmation

### Changed

- `install oneagent`: replaced legacy shell/exe wrapper with the V2 flow; `ONEAGENT_POC` feature flag removed, V2 is now unconditional
- GKE Autopilot detection now uses node name prefix (`gk3-`) instead of kube-system namespace annotation, which is the officially documented signal and more reliably available

## [0.2.25] - 2026-06-17

### Added

- `install oneagent`: pre-flight connectivity checks — TCP-probes all required Dynatrace endpoints in parallel before installation and prints latency or error per endpoint; failures are non-blocking (warning shown, install continues)
- `install oneagent`: automatically determine target OS and architecture from the Dynatrace API before downloading the installer

### Changed

- `update otel` is now hidden behind the `Experimental` feature flag; it remains fully functional but is only visible and accessible when `--experimental` or `DTWIZ_EXPERIMENTAL=true` is set
- `setup` flow excludes `update otel` from the actionable recommendation list when the `Experimental` flag is not enabled

## [0.2.24] - 2026-06-15

### Added

- `featureflags` package: new `Experimental` feature flag, enabled via `--experimental` flag or `DTWIZ_EXPERIMENTAL=true` env var

### Changed

- `install docker` and `install demo` are now hidden behind the `Experimental` feature flag; they remain fully functional but are only visible and accessible when the flag is enabled

### Fixed

- `uninstall oneagent`: remove the residual `/opt/dynatrace/oneagent` stub directory that the vendor uninstall script leaves behind on Linux; a warning is printed (and uninstall still succeeds) if the cleanup fails

## [0.2.23] - 2026-06-11

### Added

- Kubernetes distribution detection extended: detects RKE2, GKE Autopilot, EKS Bottlerocket, and `kind` sub-variants via kubectl probes

### Changed

- Access-token auth is now opt-in and flag-only: it activates only when `--access-token` is passed explicitly and is no longer read from the `DT_ACCESS_TOKEN` env var. This prevents a leftover `DT_ACCESS_TOKEN` from silently switching Classic API calls off the platform token. When `--access-token` is absent, the platform token is used for Classic API calls.

### Fixed

- `install aws`: accept HTTP 202 from the extension install endpoint (normal response when the extension is already installed)
- `install aws`: resolve latest installed `da-aws` extension version dynamically for monitoring config creation; avoids 404 caused by a hardcoded version mismatch
- `install aws`: use the latest CloudFormation template URL; fixes 403 returned by the previously pinned (retired) version
- `install aws`: enable monitoring config and credentials after CloudFormation deploy (aligns with `dtctl enable aws monitoring` behaviour)
- `watch`: add cloud-platform signal line (AWS metrics + `da-*` logs by `aws.resource.type`) scoped to the installed account; surfaces activity before Smartscape topology builds up
- `watch`: escape AWS account ID before interpolating into DQL to prevent injection via malformed account IDs

## [0.2.22] - 2026-06-09

### Fixed

- `install otel-python`: check that Python is installed before scanning for projects; avoids a confusing error when Python is not on the system

## [0.2.21] - 2026-06-08

### Added

- `dtwiz uninstall otel`: interactive picker when multiple Dynatrace OTel Collector instances are found (running or installed); Docker container support; "Uninstall all" option for multiple instances
- `dtwiz update otel`: interactive running-collector picker when `--config` is omitted; supports container-based collectors including config extract/patch/write-back for Docker-managed configs

### Changed

- Kubernetes DynaKube template: pin ActiveGate, EEC, CodeModules, and node agent images to specific build tags
- Kubernetes DynaKube template: right-size memory and CPU requests/limits to better match observed usage

## [0.2.20] - 2026-06-03

### Fixed

- Kubernetes operator: switch Helm chart registry from ECR to `ghcr.io/dynatrace/dynatrace-operator`, pin to nightly build (`0.0.0-nightly-chart`)

## [0.2.19] - 2026-06-01

### Added

- Windows install script (`install.ps1`) now adds Windows Security exclusion instructions and handles long path enablement to prevent the binary from being blocked
- Contributing docs for testing (`docs/contributing/testing.md`) and pull requests (`docs/contributing/pull-requests.md`)

### Changed

- OTel Collector is now installed to `~/opentelemetry/` (user home directory) instead of the current working directory to avoid permission issues
- Recommender doesn't exit early when OneAgent is installed
- Project detection is faster on large directory trees, no longer depth-limited, skips Windows system directories
- `install otel` and `install otel-node` now wire the `--project` flag through to the Node.js OTel installer

## [0.2.18] - 2026-05-21

### Changed

- Platform token (`--platform-token` / `DT_PLATFORM_TOKEN`) is now the primary required credential; access token (`--access-token` / `DT_ACCESS_TOKEN`) is optional and used only when explicitly configured

## [0.2.17] - 2026-05-19

### Added

- `dtwiz install otel-node` now auto-installs project dependencies (`npm install` / `yarn`) before instrumentation when `node_modules` is missing
- Node.js OTel service names are now derived from the project directory name instead of the full path
- E2E integration tests for Node.js and Java OTel instrumentation, with fixture apps (`test/fixtures/node-http`, `test/fixtures/java-maven`)
- OneAgent v2 installer scaffold (`pkg/installer/oneagent_v2.go`) with `InstallOptions` / `AgentConfig` types and a `--oneagent-poc` feature flag
- `main`-branch snapshot install channel: `install.sh` and `install.ps1` now support `DTWIZ_CHANNEL=main` for bleeding-edge builds
- Contributing guide: feature and bug request issue descriptions (`docs/contributing/issues.md`)
- Git hooks (`commit-msg`), `CODEOWNERS`, and PR-title enforcement workflow

### Changed

- OTel process wait timeout shortened to reduce time spent waiting for instrumented processes to start

### Fixed

- Ingest watch is now skipped when the user cancels an installation, instead of watching indefinitely after a no-op

## [0.2.16] - 2026-05-12

### Added

- `dtwiz install otel-java` — Java auto-instrumentation now fully implemented: detects Maven and Gradle projects (single-module and multi-module), builds the project before instrumentation, attaches the OTel Java agent, and detects the running process by port; `dtwiz uninstall otel` gracefully terminates instrumented JVM processes
- `dtwiz install otel-node` — Node.js auto-instrumentation: detects Next.js and Nuxt.js projects, injects OTel SDK via a register file, fails fast when project dependencies are not installed; `dtwiz uninstall otel` removes Node.js OTel artifacts
- `--extensions` switch to `dtwiz status` to test common HTTP client and token usage
- `pkg/extensions` — new package with Platform Extensions v2 API client wrappers (`InstallExtension`, `ListMonitoringConfigs`, `CreateMonitoringConfig`, `DeleteMonitoringConfig`) wired into the AWS installer
- Feature flags package (`pkg/featureflags`) for runtime feature toggling
- Centralized HTTP client (`pkg/client`) with `ClassicClient` (API token auth) and `PlatformClient` (Bearer/platform token auth)
- E2E test infrastructure with `install otel-python` test

### Changed

- AWS `install` now activates `com.dynatrace.extension.da-aws` via Platform Extensions v2 API before creating monitoring configurations
- OTel Collector update: minor UX improvements
- Updated QuickStart app link
- `refactor(cmd)`: commands now use the `pkg/display` package for consistent output formatting

### Fixed

- Extensions: `CreateMonitoringConfig` now POSTs a single `{scope,value}` object; Platform v2 endpoint rejects bulk arrays with HTTP 400
- AWS CloudFormation deploy: capture stderr so failures report the actual AWS CLI error instead of a bare exit status
- AWS: DT API calls are now gated behind dry-run guard and user confirmation
- Debug HTTP response body capped at 2048 bytes to prevent large/sensitive payloads appearing on stderr
- Improved instrumented process detection (cross-platform, including Windows)

## [0.2.15] - 2026-04-22

### Added

- `dtwiz install demo`: new command that downloads and extracts the schnitzel 4-service Python demo app, installs Python if missing (via brew/apt/dnf/winget), and wires it up to Dynatrace OTel monitoring end-to-end
- `dtwiz watch`: live polling for new data ingested into Dynatrace, with a `--from` flag for a custom DQL start timestamp
- Watch started in parallel with AWS CloudFormation deploy
- `--yes` / `-y` persistent flag on `install`, `update`, and `uninstall` command groups to skip all interactive confirmation prompts
- `--project <path>` flag on `install otel` and `install otel-python` to pre-select a project directory and skip interactive project scanning

### Changed

- Refactored `confirmProceed()` and shared `AutoConfirm` variable from `pkg/installer/kubernetes.go` into `pkg/installer/installer.go` where other shared utilities live
- Lambda instrumentation now runs before watch starts

### Fixed

- Quoted absolute timestamps in `watch --from` DQL queries
- Removed lambda-specific waiting message in favor of `watch`

## [0.2.14] - 2026-04-17

### Fixed

- OTel Python: fix detection of already-running processes

## [0.2.13] - 2026-04-16

### Fixed

- Post-install service polling: widen smartscape query window from 1m to 3m to reduce missed services

## [0.2.12] - 2026-04-16

### Fixed

- Fix test mocks to include Grail query `state` field required since v0.2.9

## [0.2.11] - 2026-04-16

### Fixed

- Windows: treat already-exited processes as successfully stopped instead of showing "Access is denied" warnings

## [0.2.10] - 2026-04-16

### Fixed

- Windows: fall back to `taskkill` when `TerminateProcess` cannot stop orphaned Python processes from a previous run

## [0.2.9] - 2026-04-16

### Fixed

- Post-install service polling: check Grail query state before using results to avoid intermittent missing services from partial responses

## [0.2.8] - 2026-04-16

### Fixed

- OTel Python: widen smartscape polling window from 1m to 3m so all instrumented services are detected

## [0.2.7] - 2026-04-16

### Fixed

- OTel install (Windows): kill running OTel Collector before downloading new binary
- Windows process detection: improve reliability of process lookups

## [0.2.6] - 2026-04-16

### Added

- Windows-specific service detection using `where.exe` and `Get-Process` for runtimes and daemons
- Preview/snapshot install support in `install.sh` and `install.ps1` via `DTWIZ_BRANCH` env variable
- GitHub Actions workflows for preview snapshot builds and cleanup

### Fixed

- OneAgent detection (Unix): check service is running via `systemctl is-active` instead of checking install directory
- OneAgent detection (Windows): verify service status is "Running", not just that the service exists
- OTel Collector detection (Windows): exclude shell processes and current process from fallback search to avoid false positives
- OTel uninstall: wait for process to fully exit before removing files; retry removal with backoff for Windows file lock issues

## [0.2.5] - 2026-04-14

### Changed

- OTel Python: refactor internals into dedicated modules for process management, venv handling, and package installation
- OTel Python: improve reliability: broken venv detection and recreation, process wait before re-instrumentation, and better install feedback

## [0.2.4] - 2026-04-14

### Changed

- OTel: reduce service detection and log ingest verification lookback window from 10 minutes to 1 minute

## [0.2.3] - 2026-04-13

### Added

- AWS Lambda: set `DT_ENABLE_ESM_LOADERS=true` automatically for Node.js runtimes
- AWS Lambda: poll Dynatrace after instrumentation and show a getting started link once each function appears as a service (uses substring match to handle the region suffix, e.g. "helloWorldNode2 in us-east-1")

## [0.2.2] - 2026-04-13

### Fixed

- OTel runtime scan: increase project search depth for more reliable detection
- OTel environment: fix service wait timeout and QuickStart app URL

### Changed

- CI: add coverage reporting to test workflow
- Makefile: add coverage targets

## [0.2.1] - 2026-04-08

### Added

- Azure and GCP cloud services now appear in recommendations when detected (shown as "coming soon", not selectable)
- `MethodAzure` and `MethodGCP` ingestion method constants
- `ComingSoon` field on `Recommendation` struct for items that are detected but not yet installable

### Changed

- Recommendation titles rewritten to focus on what gets monitored rather than method names (e.g. "This machine's services (via OneAgent)" instead of "Install Dynatrace OneAgent on this host")
- Recommendation header changed to "What do you want to monitor?"
- Removed `→ dtwiz install <method>` command hints from recommendation display

## [0.2.0] - 2026-04-07

### Added

- `dtwiz install aws-lambda` — instrument all Lambda functions in the current AWS region with the Dynatrace Lambda Layer (auto-detect runtime, fetch layer ARN from DT API, set connection env vars)
- `dtwiz uninstall aws-lambda` — remove Dynatrace Lambda Layer and DT\_\* env vars from all instrumented functions
- `dtwiz install aws` now runs Lambda instrumentation in parallel alongside CloudFormation deployment (non-fatal, skipped in dry-run)
- Skip Dynatrace-internal Lambda functions (`DynatraceApiClientFunction`) during install and uninstall
- Skip container image Lambda functions (layers not supported)
- `--verbose`/`-v` flag (count-based): enables verbose debug output
- `--debug`/`-vv` enables debug logging
- Active DT environment URL shown after banner in `dtwiz setup`
- Access token and platform token validation before every command
- CLI login hints when cloud/k8s tools are not detected during analysis
- OpenSpec workflow for planning changes (`openspec/` directory)
- GitHub Actions: run tests on PRs

## [0.1.4] - 2026-03-27

### Added

- GCP detection: detect project, account, and services (Compute VMs, GKE, Cloud Functions, Cloud Run, Cloud SQL, GCS Buckets) via `gcloud` CLI
- Docker variant detection: identify Docker Desktop, Rancher Desktop, OrbStack, and Colima

### Changed

- ASCII banner now rendered in purple (bold magenta)
- System analysis summary: `none` replaced with `<none>` for undetected components
- System analysis summary: muted text uses `color.Faint` style
- Simplified OTel Collector summary line (show binary path only, drop config path)
- Kubernetes summary: show distribution name directly instead of `dist=` prefix

## [0.1.3] - 2026-03-26

### Added

- ASCII banner displayed on `dtwiz setup`, `dtwiz` (no command), and `dtwiz --help`
- Banner includes version number and tagline "HASTA LA VISTA - BLIND SPOTS!"

## [0.1.2] - 2026-03-23

### Changed

- All `install` commands now use a consistent "Proceed with installation?" confirmation prompt
- Overhauled OTel install preview UI: purple title, separator-based config blocks, numbered sections (1) Collector, 2) Python), intro line for two-part installs
- Running OTel Collector processes are now detected before install and shown in the preview with their PID and binary path; stopped unconditionally without a separate prompt
- `install otel-python` standalone preview now matches the style of other installers (purple title, separator, purple "Steps:" header)
- Removed unofficial support disclaimer from README

## [0.1.1] - 2026-03-23

### Changed

- Renamed Go module path and all repository references from `dietermayrhofer/dtwiz` to `dynatrace-oss/dtwiz`

## [0.1.0] - 2026-03-23

### Added

- Initial release of **dtwiz** — zero-config Dynatrace observability setup CLI
- `dtwiz setup` — interactive analyze → recommend → pick → install workflow
- `dtwiz analyze` — detect platform, Docker, Kubernetes, OneAgent, OTel Collector, AWS, Azure, services (Linux, macOS, Windows)
- `dtwiz recommend` — priority-ranked ingestion recommendations
- `dtwiz status` — connection status and system analysis
- `dtwiz install oneagent` — full-stack OneAgent with optional `--host-group`, supports Linux/macOS/Windows
- `dtwiz install kubernetes` — Dynakube CR with `cloudNativeFullStack` mode via Helm
- `dtwiz install docker` — Docker monitoring via OneAgent container
- `dtwiz install otel-collector` — OpenTelemetry Collector with Dynatrace exporter, config auto-generated from template
- `dtwiz install otel-python` — Python auto-instrumentation with project detection, process management, and DQL log poll
- `dtwiz install otel-java` — Java auto-instrumentation (stub)
- `dtwiz install aws` — AWS CloudWatch / metric streams integration
- `dtwiz install azure` — Azure cloud integration (stub)
- `dtwiz install gcp` — GCP integration (stub)
- `dtwiz update otel` — patch an existing OTel Collector config in-place
- `dtwiz uninstall` — OneAgent, Kubernetes, OTel, AWS, self; all with `--dry-run`
- `dtwiz version` — build-time version injection via ldflags
- Bootstrap install scripts (`scripts/install.sh`, `scripts/install.ps1`)
- Embedded Go templates for Dynakube CR, OTel Collector config, and AWS config

[Unreleased]: https://github.com/dynatrace-oss/dtwiz/compare/v1.19.0...HEAD
[1.19.0]: https://github.com/dynatrace-oss/dtwiz/compare/v1.18.1...v1.19.0
[1.18.1]: https://github.com/dynatrace-oss/dtwiz/compare/v1.18.0...v1.18.1
[1.18.0]: https://github.com/dynatrace-oss/dtwiz/compare/v1.17.0...v1.18.0
[1.17.0]: https://github.com/dynatrace-oss/dtwiz/compare/v1.16.0...v1.17.0
[1.16.0]: https://github.com/dynatrace-oss/dtwiz/compare/v1.15.0...v1.16.0
[1.15.0]: https://github.com/dynatrace-oss/dtwiz/compare/v1.14.0...v1.15.0
[1.14.0]: https://github.com/dynatrace-oss/dtwiz/compare/v1.13.0...v1.14.0
[1.13.0]: https://github.com/dynatrace-oss/dtwiz/compare/v1.12.0...v1.13.0
[1.12.0]: https://github.com/dynatrace-oss/dtwiz/compare/v1.11.0...v1.12.0
[1.11.0]: https://github.com/dynatrace-oss/dtwiz/compare/v1.10.0...v1.11.0
[1.10.0]: https://github.com/dynatrace-oss/dtwiz/compare/v1.9.0...v1.10.0
[1.9.0]: https://github.com/dynatrace-oss/dtwiz/compare/v1.8.1...v1.9.0
[1.8.1]: https://github.com/dynatrace-oss/dtwiz/compare/v1.8.0...v1.8.1
[1.8.0]: https://github.com/dynatrace-oss/dtwiz/compare/v1.7.0...v1.8.0
[1.7.0]: https://github.com/dynatrace-oss/dtwiz/compare/v1.6.0...v1.7.0
[1.6.0]: https://github.com/dynatrace-oss/dtwiz/compare/v1.5.1...v1.6.0
[1.5.1]: https://github.com/dynatrace-oss/dtwiz/compare/v1.5.0...v1.5.1
[1.5.0]: https://github.com/dynatrace-oss/dtwiz/compare/v1.4.0...v1.5.0
[1.4.0]: https://github.com/dynatrace-oss/dtwiz/compare/v1.3.0...v1.4.0
[1.3.0]: https://github.com/dynatrace-oss/dtwiz/compare/v1.2.0...v1.3.0
[1.2.0]: https://github.com/dynatrace-oss/dtwiz/compare/v1.1.0...v1.2.0
[1.1.0]: https://github.com/dynatrace-oss/dtwiz/compare/v1.0.1...v1.1.0
[1.0.1]: https://github.com/dynatrace-oss/dtwiz/compare/v1.0.0...v1.0.1
[1.0.0]: https://github.com/dynatrace-oss/dtwiz/compare/v0.2.30...v1.0.0
[0.2.30]: https://github.com/dynatrace-oss/dtwiz/compare/v0.2.29...v0.2.30
[0.2.29]: https://github.com/dynatrace-oss/dtwiz/compare/v0.2.28...v0.2.29
[0.2.28]: https://github.com/dynatrace-oss/dtwiz/compare/v0.2.27...v0.2.28
[0.2.27]: https://github.com/dynatrace-oss/dtwiz/compare/v0.2.26...v0.2.27
[0.2.26]: https://github.com/dynatrace-oss/dtwiz/compare/v0.2.25...v0.2.26
[0.2.25]: https://github.com/dynatrace-oss/dtwiz/compare/v0.2.24...v0.2.25
[0.2.24]: https://github.com/dynatrace-oss/dtwiz/compare/v0.2.23...v0.2.24
[0.2.23]: https://github.com/dynatrace-oss/dtwiz/compare/v0.2.22...v0.2.23
[0.2.22]: https://github.com/dynatrace-oss/dtwiz/compare/v0.2.21...v0.2.22
[0.2.21]: https://github.com/dynatrace-oss/dtwiz/compare/v0.2.20...v0.2.21
[0.2.20]: https://github.com/dynatrace-oss/dtwiz/compare/v0.2.19...v0.2.20
[0.2.19]: https://github.com/dynatrace-oss/dtwiz/compare/v0.2.18...v0.2.19
[0.2.18]: https://github.com/dynatrace-oss/dtwiz/compare/v0.2.17...v0.2.18
[0.2.17]: https://github.com/dynatrace-oss/dtwiz/compare/v0.2.16...v0.2.17
[0.2.16]: https://github.com/dynatrace-oss/dtwiz/compare/v0.2.15...v0.2.16
[0.2.15]: https://github.com/dynatrace-oss/dtwiz/compare/v0.2.14...v0.2.15
[0.2.14]: https://github.com/dynatrace-oss/dtwiz/compare/v0.2.13...v0.2.14
[0.2.13]: https://github.com/dynatrace-oss/dtwiz/compare/v0.2.12...v0.2.13
[0.2.12]: https://github.com/dynatrace-oss/dtwiz/compare/v0.2.11...v0.2.12
[0.2.11]: https://github.com/dynatrace-oss/dtwiz/compare/v0.2.10...v0.2.11
[0.2.10]: https://github.com/dynatrace-oss/dtwiz/compare/v0.2.9...v0.2.10
[0.2.9]: https://github.com/dynatrace-oss/dtwiz/compare/v0.2.8...v0.2.9
[0.2.8]: https://github.com/dynatrace-oss/dtwiz/compare/v0.2.7...v0.2.8
[0.2.7]: https://github.com/dynatrace-oss/dtwiz/compare/v0.2.6...v0.2.7
[0.2.6]: https://github.com/dynatrace-oss/dtwiz/compare/v0.2.5...v0.2.6
[0.2.5]: https://github.com/dynatrace-oss/dtwiz/compare/v0.2.4...v0.2.5
[0.2.4]: https://github.com/dynatrace-oss/dtwiz/compare/v0.2.3...v0.2.4
[0.2.3]: https://github.com/dynatrace-oss/dtwiz/compare/v0.2.2...v0.2.3
[0.2.2]: https://github.com/dynatrace-oss/dtwiz/compare/v0.2.1...v0.2.2
[0.2.1]: https://github.com/dynatrace-oss/dtwiz/compare/v0.2.0...v0.2.1
[0.2.0]: https://github.com/dynatrace-oss/dtwiz/compare/v0.1.4...v0.2.0
[0.1.4]: https://github.com/dynatrace-oss/dtwiz/compare/v0.1.3...v0.1.4
[0.1.3]: https://github.com/dynatrace-oss/dtwiz/compare/v0.1.2...v0.1.3
[0.1.2]: https://github.com/dynatrace-oss/dtwiz/compare/v0.1.1...v0.1.2
[0.1.1]: https://github.com/dynatrace-oss/dtwiz/compare/v0.1.0...v0.1.1
[0.1.0]: https://github.com/dynatrace-oss/dtwiz/releases/tag/v0.1.0
