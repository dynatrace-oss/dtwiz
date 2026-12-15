# Spec Delta

## MODIFIED Requirements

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

- **GIVEN** the resolved collector port 4318 (from config or fallback) has nothing listening on it
- **WHEN** `dtwiz install otel-java` (or `otel-node` / `otel-python`) completes instrumentation
- **THEN** the install succeeds (env vars are written, startup script is updated)
- **THEN** the install summary lists the step `OTel Collector: nothing listens on 127.0.0.1:4318` with the indented line `Run: dtwiz install otel-collector`
- **THEN** no separate warning is printed outside the summary
- **THEN** the process exits with a non-error exit code

#### Scenario: Standalone flow — collector listening on the resolved port

- **GIVEN** a collector listens on the resolved port 4320
- **WHEN** `dtwiz install otel-node` completes instrumentation
- **THEN** the install summary contains `ok       OTel Collector: found on port 4320`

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

- **GIVEN** nothing listens on the resolved collector port 4318
- **WHEN** `dtwiz install otel-go` completes instrumentation
- **THEN** the install summary lists the step `OTel Collector: nothing listens on 127.0.0.1:4318`
- **AND** the step has the indented line `Run: dtwiz install otel-collector`
- **AND** no separate warning is printed outside the summary
- **AND** the command exits with a non-error exit code

#### Scenario: Collector listening on the resolved port

- **GIVEN** a collector listens on the resolved port 4320
- **WHEN** `dtwiz install otel-dotnet --project ./billing-web --yes` completes instrumentation
- **THEN** the install summary contains `ok       OTel Collector: found on port 4320`
