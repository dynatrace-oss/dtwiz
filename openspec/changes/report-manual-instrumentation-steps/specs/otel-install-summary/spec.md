# Spec Delta

## Purpose

Shows the user, at the end of an OpenTelemetry install, what dtwiz did automatically and which steps are still needed before data reaches Dynatrace, in one block that the run output and the ingest watch do not hide.

## ADDED Requirements

### Requirement: A summary follows every confirmed run that instruments an application

After a confirmed run of `dtwiz setup`, `dtwiz install otel`, `install otel-go`, `install otel-dotnet`, `install otel-python`, `install otel-node` or `install otel-java` in which dtwiz instrumented an application or tried to, the system SHALL print one summary block after the run output and before the ingest watch starts. A selected project for which dtwiz finds no entrypoint counts as tried.

#### Scenario: Go project in the bundled flow

- **GIVEN** `./shop` is a Go project with the services `api` and `worker`
- **WHEN** the user runs `dtwiz install otel --project ./shop --yes` and both services are built and launched
- **THEN** after the process summary and before the ingest watch, a block starts with the heading `What dtwiz did`
- **AND** the block lists the OTel Collector, `api` and `worker`

#### Scenario: Standalone .NET command

- **GIVEN** `./billing-web` is a .NET project and a collector listens on port 4318
- **WHEN** the user runs `dtwiz install otel-dotnet --project ./billing-web --yes`
- **THEN** the summary block is printed before the ingest watch starts

### Requirement: No summary when nothing was instrumented

The system SHALL NOT print the summary block after `--dry-run`, after a declined confirmation, after a skipped project selection, after selecting an entry of the unsupported-language list, after `dtwiz install otel-collector`, or when the collector installation fails.

#### Scenario: Dry run

- **WHEN** the user runs `dtwiz install otel --project ./shop --dry-run`
- **THEN** the preview ends with the `dry-run` status line
- **AND** no `What dtwiz did` heading is printed

#### Scenario: Declined confirmation

- **GIVEN** the preview of `dtwiz install otel-go --project ./shop` is shown
- **WHEN** the user answers `n`
- **THEN** the command exits with exit code 0 and prints no summary block

#### Scenario: Unsupported language selected

- **GIVEN** the project prompt of `dtwiz install otel` is shown
- **WHEN** the user enters `p` and confirms the install
- **THEN** the collector is installed and no summary block is printed
- **AND** the watch footer shows the PHP guide link

#### Scenario: Skip selected

- **GIVEN** the project prompt of `dtwiz install otel` is shown
- **WHEN** the user enters `s` and confirms the install
- **THEN** the collector is installed and no summary block is printed

#### Scenario: Collector installation fails

- **GIVEN** `./shop` is a Go project without a usable Go toolchain
- **WHEN** the user runs `dtwiz install otel --project ./shop --yes` and the collector fails to start
- **THEN** the collector error is reported and the command exits with exit code 1
- **AND** no summary block is printed, so no environment variables for the collector are shown as ready to use

### Requirement: The summary lists what dtwiz did

Under the heading `What dtwiz did`, the summary SHALL list one entry for the OTel Collector first, then exactly one entry for each service that dtwiz built or tried to launch, in the order in which the results occurred. Services that dtwiz did not try to build appear only in a step under `What you still need to do`. Each entry SHALL start with the label `ok`, `partial` or `failed`, followed by `<subject>: <result>`.

#### Scenario: Every service instrumented

- **GIVEN** the services `api` (PID 4711) and `worker` (PID 4712) of `./shop` were built and launched with compile-time instrumentation, and the collector runs on port 4318
- **WHEN** the summary is printed
- **THEN** it contains `ok       OTel Collector: running on port 4318`
- **AND** `ok       api: instrumented and launched (PID 4711)`
- **AND** `ok       worker: instrumented and launched (PID 4712)`
- **AND** it has no `What you still need to do` part

#### Scenario: Service that failed to build

- **GIVEN** the service `reports` of `./shop` failed to build with every method
- **WHEN** the summary is printed
- **THEN** it contains `failed   reports: build failed`

### Requirement: Partly instrumented services show their limit and guide

A service that runs with reduced instrumentation SHALL be listed under `What dtwiz did` with the label `partial`, a result that states what is instrumented, and the guide link on an indented line `Guide: <url>` below it. It SHALL NOT be listed as a step under `What you still need to do`.

#### Scenario: Go client-only fallback

- **GIVEN** the service `worker` of `./shop` was built with client-only instrumentation and launched with PID 4712
- **WHEN** the summary is printed
- **THEN** it contains `partial  worker: launched (PID 4712), traces outgoing HTTP calls only`
- **AND** the next line is the indented `Guide: https://dt-url.net/otel-go`
- **AND** `worker` is not named under `What you still need to do`

### Requirement: The summary lists the steps still needed for data to reach Dynatrace

Under the heading `What you still need to do`, the summary SHALL list, numbered from 1, each step without which no data, or no data of a service, reaches Dynatrace. Below each step it SHALL show the details that apply, each on an indented line: `Guide: <url>`, `Set these environment variables:` with one variable per line in the format of the user's shell, `File: <path>` and `Log: <path>`. The part SHALL be left out when no step is left.

#### Scenario: Go services left to manual steps

- **GIVEN** in `./shop` the service `api` was launched and the service `reports` failed to build with every method, with the collector on port 4318
- **WHEN** the summary is printed
- **THEN** under `What you still need to do` it contains `1. ./shop: instrument these services by hand`
- **AND** below it the indented lines `reports: build failed`, `Guide: https://dt-url.net/otel-go` and `Set these environment variables:`
- **AND** the variables include `OTEL_EXPORTER_OTLP_ENDPOINT` with the value `http://127.0.0.1:4318`
- **AND** no Dynatrace token appears in the block

#### Scenario: Whole Go project left to manual steps

- **GIVEN** `./shop` is a Go project and no Go toolchain is found on the PATH
- **WHEN** the user runs `dtwiz install otel --project ./shop --yes` and the collector starts
- **THEN** the summary contains `1. ./shop: instrument the application by hand: no Go toolchain was found on PATH`
- **AND** the command exits with exit code 0

#### Scenario: Environment variables on Windows

- **GIVEN** the summary contains a step with environment variables
- **WHEN** dtwiz runs on Windows
- **THEN** each variable is shown in the PowerShell format that dtwiz uses for environment variables on Windows

### Requirement: A failed service gets a step when the user can fix it

When a service failed and the user can act on it, the summary SHALL list the failure under `What dtwiz did` and add a step under `What you still need to do` that says what to do. A service that exits at start-up SHALL get a step with its log file.

#### Scenario: Service exits at start-up

- **GIVEN** the .NET service `Billing.Api` of `./billing-web` exits during the settling time because its port is taken, and its log is `/home/dev/.opentelemetry/dotnet-logs/Billing.Api.log`
- **AND** the service `Billing.Worker` started
- **WHEN** the summary is printed
- **THEN** it contains `failed   Billing.Api: failed to start`
- **AND** a step `Billing.Api: check the log, fix the cause and run the command again` with the indented line `Log: /home/dev/.opentelemetry/dotnet-logs/Billing.Api.log`
- **AND** the command exits with exit code 0

### Requirement: The summary is printed when an attempted instrumentation fails

When instrumentation was tried and the command ends with an error, the system SHALL print the summary block before the error message. Exit codes SHALL follow the instrumentation result: exit code 1 only when every attempt to instrument failed.

#### Scenario: Every Go build fails

- **GIVEN** every service of `./shop` fails to build with both methods
- **WHEN** the user runs `dtwiz install otel --project ./shop --yes`
- **THEN** the summary lists the collector as `ok` and each service as `failed`
- **AND** it lists the manual-instrumentation step for `./shop`
- **AND** the error message follows the summary and the command exits with exit code 1

#### Scenario: No .NET service starts

- **GIVEN** every launched service of `./billing-web` exits during start-up
- **WHEN** the run ends
- **THEN** the summary lists each service as `failed` with a step that names its log
- **AND** the command exits with exit code 1

### Requirement: The collector entry names its port or becomes a step

In `dtwiz setup` and `dtwiz install otel`, the collector entry SHALL be `ok       OTel Collector: running on port <port>`. The standalone commands SHALL check the resolved port: when it answers, the entry SHALL be `ok       OTel Collector: found on port <port>`; when it does not, the summary SHALL list the step `OTel Collector: nothing listens on 127.0.0.1:<port>` with the indented line `Run: dtwiz install otel-collector`.

#### Scenario: Bundled flow on a non-default port

- **GIVEN** port 4318 is taken, so the collector is configured on port 4320
- **WHEN** `dtwiz install otel` instruments a project and the summary is printed
- **THEN** it contains `ok       OTel Collector: running on port 4320`

#### Scenario: Standalone command finds the collector

- **GIVEN** a collector listens on port 4318
- **WHEN** `dtwiz install otel-go --project ./shop --yes` finishes
- **THEN** the summary contains `ok       OTel Collector: found on port 4318`

#### Scenario: Standalone command finds no collector

- **GIVEN** nothing listens on the resolved port 4318
- **WHEN** `dtwiz install otel-dotnet --project ./billing-web --yes` finishes
- **THEN** the summary lists the step `OTel Collector: nothing listens on 127.0.0.1:4318` with `Run: dtwiz install otel-collector` below it
- **AND** no separate warning is printed outside the summary
- **AND** the command exits with exit code 0

### Requirement: Summary output does not depend on the terminal

The summary SHALL be a list framed by two divider lines of fixed length, without a right border and without any layout that depends on the terminal width. Without a TTY, it SHALL be the same text without colour codes. Links SHALL be printed as plain URLs.

#### Scenario: Output redirected to a file

- **WHEN** the user runs `dtwiz install otel-go --project ./shop --yes > install.log`
- **THEN** `install.log` contains the summary with the same lines as on a terminal
- **AND** it contains no ANSI colour codes and no hyperlink escape sequences

#### Scenario: Long line

- **GIVEN** a step whose project path is longer than the terminal is wide
- **WHEN** the summary is printed
- **THEN** the terminal wraps the line and no border character is misplaced

### Requirement: The watch footer reminds of open steps in two lines at most

When the summary listed at least one step, the post-install watch footer SHALL show, above the QuickStart line and after a pointing finger emoji, `<n> step still needs you, see "What you still need to do" above` (`steps still need` for more than one). When the steps carry guide links, a second line SHALL show the first link as `→ <url>`, followed by `(+N more above)`, where N is the number of other distinct links, when such links exist.

#### Scenario: One step with a guide

- **GIVEN** the summary listed one step with `Guide: https://dt-url.net/otel-go`
- **WHEN** the watch screen is drawn
- **THEN** the footer shows `1 step still needs you, see "What you still need to do" above`
- **AND** the next line shows `→ https://dt-url.net/otel-go`
- **AND** the QuickStart line follows

#### Scenario: Several steps with two different guides

- **GIVEN** the summary listed three steps, two with the Go guide and one with `File: /srv/shop/web/index.html` and a different guide link
- **WHEN** the watch screen is drawn
- **THEN** the footer shows `3 steps still need you, see "What you still need to do" above`
- **AND** the next line shows `→ https://dt-url.net/otel-go (+1 more above)`
- **AND** the reminder takes no more than these two lines

#### Scenario: Step without a guide

- **GIVEN** the only step is `OTel Collector: nothing listens on 127.0.0.1:4318`
- **WHEN** the watch screen is drawn
- **THEN** the footer shows `1 step still needs you, see "What you still need to do" above` and no link line

#### Scenario: Partial service only

- **GIVEN** the summary listed one `partial` service and no step
- **WHEN** the watch screen is drawn
- **THEN** the footer shows no reminder and only the QuickStart line

### Requirement: A project without an entrypoint in the bundled flow becomes a step

When the user selects a Node.js or Python project in `dtwiz setup` or `dtwiz install otel` and dtwiz finds no entrypoint for it, the confirmed run SHALL install the collector and the summary SHALL list a step for the project that says what is missing.

#### Scenario: Node.js project without an entrypoint

- **GIVEN** `./storefront` has a `package.json` but no recognizable entrypoint or framework
- **WHEN** the user runs `dtwiz install otel --project ./storefront --yes`
- **THEN** the summary contains `1. ./storefront: instrument the application by hand: no supported entrypoint or framework found`
- **AND** below it `Guide: https://docs.dynatrace.com/docs/ingest-from/opentelemetry/walkthroughs/nodejs`

#### Scenario: Python project without an entrypoint

- **GIVEN** `./reports` has a `requirements.txt` but none of the entrypoint files that dtwiz looks for
- **WHEN** the user runs `dtwiz install otel --project ./reports --yes`
- **THEN** the summary contains `1. ./reports: add an entrypoint (main.py, app.py, run.py, server.py, manage.py, wsgi.py, asgi.py or [project.scripts] in pyproject.toml) and run dtwiz again`

### Requirement: Manual RUM tag placement is a step

With the `Experimental` feature flag on, when an instrumentation plan ran and RUM detection returned the manual injection mode, the summary SHALL list a step to add the RUM JavaScript tag, with the indented line `File: <path>` when a target file was identified. Without the flag, or when no plan ran, no RUM entry SHALL appear.

#### Scenario: Manual mode with a known file

- **GIVEN** `--experimental` is set (or `DTWIZ_EXPERIMENTAL=true`) and RUM detection for `./shop` returns the manual mode with the target `/srv/shop/web/index.html`
- **WHEN** the user confirms `dtwiz install otel --project ./shop --experimental`
- **THEN** the summary lists the step `RUM: add the RUM JavaScript tag to your HTML pages`
- **AND** below it `File: /srv/shop/web/index.html`

#### Scenario: Manual mode without a known file

- **GIVEN** `--experimental` is set and RUM detection returns the manual mode without a target file
- **WHEN** the run is confirmed
- **THEN** the summary lists the step `RUM: add the RUM JavaScript tag to your HTML pages` without a `File:` line

#### Scenario: No plan ran

- **GIVEN** `--experimental` is set and RUM detection for the current directory returns the manual mode
- **WHEN** the user enters `r` in the project prompt of `dtwiz install otel` and confirms the install
- **THEN** the collector is installed and no summary block is printed

#### Scenario: Flag off

- **GIVEN** neither `--experimental` nor `DTWIZ_EXPERIMENTAL=true` is set
- **WHEN** `dtwiz install otel --project ./shop --yes` finishes
- **THEN** the summary contains no line that starts with `RUM:`
