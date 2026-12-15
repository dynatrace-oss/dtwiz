# Spec: Route App Telemetry Through Local OTel Collector on Install

## Overview

When `dtwiz install otel` (bundled flow) or any standalone `install otel-java / otel-node / otel-python`
command instruments an application, the instrumented app SHALL send its telemetry to the locally running
OTel Collector rather than directly to the Dynatrace API endpoint. The collector is the single egress
point that holds Dynatrace credentials and handles forwarding.

---

## Requirements

### Requirement: Instrumented apps target the local OTel Collector

When `dtwiz` sets up auto-instrumentation for any supported runtime, the generated environment for the
instrumented process SHALL set `OTEL_EXPORTER_OTLP_ENDPOINT` to the local collector's HTTP OTLP endpoint
(`http://127.0.0.1:<port>`). No Dynatrace API URL SHALL appear in the app's OTLP endpoint variable.

#### Scenario: Java app instrumented via `install otel` (bundled)

- **GIVEN** `dtwiz install otel` is run and a Java project is selected
- **WHEN** the instrumented process is launched
- **THEN** `OTEL_EXPORTER_OTLP_ENDPOINT` is set to `http://127.0.0.1:<collectorHTTPPort>`

#### Scenario: Node.js app instrumented via `install otel` (bundled)

- **GIVEN** `dtwiz install otel` is run and a Node.js project is selected
- **WHEN** the instrumented process is launched
- **THEN** `OTEL_EXPORTER_OTLP_ENDPOINT` is set to `http://127.0.0.1:<collectorHTTPPort>`

#### Scenario: Python app instrumented via `install otel` (bundled)

- **GIVEN** `dtwiz install otel` is run and a Python project is selected
- **WHEN** the instrumented process is launched
- **THEN** `OTEL_EXPORTER_OTLP_ENDPOINT` is set to `http://127.0.0.1:<collectorHTTPPort>`

#### Scenario: Java app instrumented via `install otel-java` (standalone)

- **GIVEN** `dtwiz install otel-java` is run and a Java project is selected
- **WHEN** the instrumented process is launched
- **THEN** `OTEL_EXPORTER_OTLP_ENDPOINT` is set to `http://127.0.0.1:<collectorHTTPPort>`

#### Scenario: Node.js app instrumented via `install otel-node` (standalone)

- **GIVEN** `dtwiz install otel-node` is run and a Node.js project is selected
- **WHEN** the instrumented process is launched
- **THEN** `OTEL_EXPORTER_OTLP_ENDPOINT` is set to `http://127.0.0.1:<collectorHTTPPort>`

#### Scenario: Python app instrumented via `install otel-python` (standalone)

- **GIVEN** `dtwiz install otel-python` is run and a Python project is selected
- **WHEN** the instrumented process is launched
- **THEN** `OTEL_EXPORTER_OTLP_ENDPOINT` is set to `http://127.0.0.1:<collectorHTTPPort>`

---

### Requirement: No Dynatrace authorization token in app process environment

When `dtwiz` sets up auto-instrumentation, the generated environment for the instrumented process
SHALL NOT include `OTEL_EXPORTER_OTLP_HEADERS` containing a Dynatrace token. The collector is
responsible for authenticating to Dynatrace; the app process has no need for that credential.

#### Scenario: Instrumented app has no OTLP authorization header

- **GIVEN** `dtwiz install otel` (or any standalone variant) instruments an application
- **WHEN** the instrumented process is launched
- **THEN** `OTEL_EXPORTER_OTLP_HEADERS` is not present in the process environment
- **THEN** no Dynatrace API token appears in any OTLP-related environment variable

---

### Requirement: The OTLP HTTP port used by the app matches the port the collector is actually configured on

The port in `OTEL_EXPORTER_OTLP_ENDPOINT` SHALL match the OTLP HTTP receiver port the collector is
configured to use. The port is resolved from the most accurate source available at the time of
instrumentation:

- **Bundled flow** (`install otel`): the port determined during collector plan preparation is used directly.
- **Standalone flows** (`install otel-java/node/python`): the port is read from the installed collector
  config file. If the config cannot be read or the port cannot be parsed, port 4318 is used as a fallback.

#### Scenario: Bundled flow — collector configured on a non-default port

- **GIVEN** port 4318 is occupied at install time, so the collector is configured to use port 4320
- **WHEN** `dtwiz install otel` instruments an application
- **THEN** `OTEL_EXPORTER_OTLP_ENDPOINT` is set to `http://127.0.0.1:4320`

#### Scenario: Standalone flow — collector installed on a non-default port

- **GIVEN** a collector is installed with OTLP HTTP on port 4320 (as recorded in its config file)
- **WHEN** `dtwiz install otel-java` instruments an application
- **THEN** `OTEL_EXPORTER_OTLP_ENDPOINT` is set to `http://127.0.0.1:4320`

#### Scenario: Standalone flow — no collector config found, fallback to 4318

- **GIVEN** no dtwiz-managed collector config file exists on disk
- **WHEN** `dtwiz install otel-java` instruments an application
- **THEN** `OTEL_EXPORTER_OTLP_ENDPOINT` is set to `http://127.0.0.1:4318`

#### Scenario: Standalone flow — no collector listening on the resolved port

- **GIVEN** the resolved collector port (from config or fallback) has nothing listening on it
- **WHEN** `dtwiz install otel-java` (or `otel-node` / `otel-python`) completes instrumentation
- **THEN** the install succeeds (env vars are written, startup script is updated)
- **THEN** a clear warning is printed: the collector is not reachable on that port and telemetry will not reach Dynatrace until a collector is started
- **THEN** the process exits with a non-error exit code

---

### Requirement: Go instrumentation guidance uses the local collector endpoint

Go services launched by dtwiz, and any Go setup instructions that dtwiz prints (environment variables the developer should set), SHALL use the local collector as the OTLP endpoint, not Dynatrace.

#### Scenario: Go project guidance shows local collector endpoint

- **GIVEN** `dtwiz install otel` selects a Go project that falls back to manual steps
- **WHEN** the environment variable guidance is printed
- **THEN** `OTEL_EXPORTER_OTLP_ENDPOINT` is shown as `http://127.0.0.1:<collectorHTTPPort>`
- **THEN** no Dynatrace token is shown in `OTEL_EXPORTER_OTLP_HEADERS`

#### Scenario: Launched Go service uses the local collector

- **GIVEN** `dtwiz install otel` builds and launches a Go service
- **WHEN** the service starts
- **THEN** its `OTEL_EXPORTER_OTLP_ENDPOINT` is `http://127.0.0.1:<collectorHTTPPort>`
- **THEN** no Dynatrace token is present in its environment

---

### Requirement: The OTel Collector config is unchanged by this feature

The collector config continues to hold the Dynatrace OTLP endpoint and authorization token.
No changes are made to how the collector forwards data to Dynatrace.

#### Scenario: Collector config still targets Dynatrace

- **GIVEN** `dtwiz install otel` runs and instruments an application
- **WHEN** the collector config is written
- **THEN** the collector's `otlp_http` exporter endpoint points to the Dynatrace API URL
- **THEN** the collector's `headers.Authorization` contains the Dynatrace token

---

### Requirement: Standalone Go and .NET commands instrument against the existing collector

`dtwiz install otel-go` and `dtwiz install otel-dotnet` SHALL instrument one project of their runtime and send its telemetry to the OTel Collector that is already installed. They SHALL NOT install, replace, stop or reconfigure a collector. The OTLP HTTP port SHALL be resolved as for the other standalone commands: read from the existing collector config file, with port 4318 when no config exists or the port cannot be parsed.

#### Scenario: Go project instrumented against a collector on a non-default port

- **GIVEN** a collector config exists with OTLP HTTP on port 4320
- **AND** `./orders-api` is a Go project
- **WHEN** the user runs `dtwiz install otel-go --project ./orders-api --yes`
- **THEN** the Go service is launched with `OTEL_EXPORTER_OTLP_ENDPOINT` set to `http://127.0.0.1:4320`
- **AND** no Dynatrace token appears in the service's environment

#### Scenario: .NET project instrumented against a collector on a non-default port

- **GIVEN** a collector config exists with OTLP HTTP on port 4320
- **AND** `./billing-web` is a .NET project
- **WHEN** the user runs `dtwiz install otel-dotnet --project ./billing-web --yes`
- **THEN** the .NET service is launched with `OTEL_EXPORTER_OTLP_ENDPOINT` set to `http://127.0.0.1:4320`
- **AND** no Dynatrace token appears in the service's environment

#### Scenario: Collector is left untouched

- **GIVEN** a collector process is running and its config file exists
- **WHEN** the user runs `dtwiz install otel-go --project ./orders-api --yes`
- **THEN** the collector process is not stopped or restarted
- **AND** the collector config file is not modified
- **AND** no collector binary is downloaded

#### Scenario: No collector config found, fallback to 4318

- **GIVEN** no collector config file exists on disk
- **WHEN** the user runs `dtwiz install otel-dotnet --project ./billing-web --yes`
- **THEN** `OTEL_EXPORTER_OTLP_ENDPOINT` is set to `http://127.0.0.1:4318`

#### Scenario: No collector listening on the resolved port

- **GIVEN** nothing listens on the resolved collector port
- **WHEN** `dtwiz install otel-go` completes instrumentation
- **THEN** the command prints `Warning: OTel Collector not reachable on 127.0.0.1:4318` with the resolved host and port
- **AND** the warning tells the user to run `dtwiz install otel-collector`
- **AND** the command exits with a non-error exit code

---

### Requirement: Standalone Go and .NET commands select a project of their own runtime

Without `--project`, `dtwiz install otel-go` and `dtwiz install otel-dotnet` SHALL scan for projects of their own runtime only and let the user pick one. With `--project`, they SHALL use the given path and SHALL reject a path that is not a project of their runtime.

#### Scenario: Projects found without --project

- **GIVEN** the scan roots contain two Go projects and one .NET project
- **WHEN** the user runs `dtwiz install otel-go`
- **THEN** only the two Go projects are listed for selection

#### Scenario: No project of the runtime found

- **GIVEN** the scan roots contain no .NET project
- **WHEN** the user runs `dtwiz install otel-dotnet`
- **THEN** the command prints the status line `no .NET projects detected`
- **AND** exits with an error
- **AND** nothing is installed or launched

#### Scenario: --project points at a different runtime

- **GIVEN** `./web-app` is a Node.js project
- **WHEN** the user runs `dtwiz install otel-go --project ./web-app`
- **THEN** the command fails with `could not detect Go project at path: ./web-app`
- **AND** nothing is installed or launched

#### Scenario: Selection is skipped

- **GIVEN** the user is shown the project list
- **WHEN** the user skips the selection
- **THEN** the command exits cleanly with exit code 0
- **AND** nothing is installed or launched

---

### Requirement: Standalone Go and .NET commands share the plan, confirmation and dry-run flow

`dtwiz install otel-go` and `dtwiz install otel-dotnet` SHALL show the same instrumentation plan preview as `dtwiz install otel` shows for that runtime, ask for one confirmation, and honor `--dry-run` and `--yes`. Each launched service SHALL be named from its own entrypoint, as in `dtwiz install otel`.

#### Scenario: Dry run

- **WHEN** the user runs `dtwiz install otel-go --project ./orders-api --dry-run`
- **THEN** the plan preview is printed
- **AND** a `dry-run` status line states that no changes were made
- **AND** no build, launch or file change happens

#### Scenario: Confirmation declined

- **GIVEN** the plan preview is shown
- **WHEN** the user answers `n` to the confirmation prompt
- **THEN** the command exits with exit code 0
- **AND** nothing is installed or launched

#### Scenario: --yes skips the prompt

- **WHEN** the user runs `dtwiz install otel-dotnet --project ./billing-web --yes`
- **THEN** no confirmation prompt is shown
- **AND** instrumentation proceeds after the preview

#### Scenario: Service names derived without --service-name

- **GIVEN** `./orders-api` is a Go project with one service whose entrypoint is `cmd/api`
- **WHEN** the user runs `dtwiz install otel-go --project ./orders-api --yes`
- **THEN** the service is launched with the service name that `dtwiz install otel` would give it

#### Scenario: Combined flow is unchanged

- **WHEN** the user runs `dtwiz install otel` and selects a Go or .NET project
- **THEN** the collector is installed or replaced and the project is instrumented, exactly as before this change

---

### Requirement: Service name flag is accepted and launched services keep their derived names

`dtwiz install otel-go` and `dtwiz install otel-dotnet` SHALL accept `--service-name <name>` with the same effect as on `dtwiz install otel-python`: each launched service keeps the name derived from its own entrypoint. The flag SHALL NOT make the command fail, and SHALL NOT be offered on `dtwiz install otel`.

#### Scenario: Flag accepted for a single-service Go project

- **GIVEN** `./orders-api` is a Go project with one service
- **WHEN** the user runs `dtwiz install otel-go --project ./orders-api --service-name checkout --yes`
- **THEN** the command does not fail because of `--service-name`
- **AND** the service is launched with the service name derived from its entrypoint, not `checkout`

#### Scenario: Flag accepted for a multi-service Go project

- **GIVEN** `./shop` is a Go project with three services
- **WHEN** the user runs `dtwiz install otel-go --project ./shop --service-name checkout --yes`
- **THEN** the command does not fail because of `--service-name`
- **AND** each of the three services is launched with the name derived from its own entrypoint

#### Scenario: Flag accepted for a .NET project

- **GIVEN** `./billing-web` is a .NET project with one runnable service
- **WHEN** the user runs `dtwiz install otel-dotnet --project ./billing-web --service-name billing --yes`
- **THEN** the command does not fail because of `--service-name`
- **AND** the service is launched with the name derived from its own entrypoint, not `billing`

#### Scenario: Manual steps for a Go project show the flag value

- **GIVEN** a Go project whose plan ends in manual steps
- **WHEN** the user runs `dtwiz install otel-go --project ./orders-api --service-name checkout`
- **THEN** the printed environment shows `OTEL_SERVICE_NAME` as `checkout`

#### Scenario: Known limitation is shared and temporary

- **GIVEN** `--service-name` has no effect on launched services for `install otel-python`, `install otel-node`, `install otel-go` and `install otel-dotnet`
- **WHEN** a later change makes the flag effective for these commands
- **THEN** this requirement is replaced by that change

#### Scenario: Flag not offered on the combined command

- **WHEN** the user runs `dtwiz install otel --service-name checkout`
- **THEN** the command fails with an unknown-flag error
