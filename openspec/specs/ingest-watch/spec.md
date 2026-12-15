# Spec: Ingest Watch

## Purpose

Define the `dtwiz watch` command that polls the Dynatrace DQL API and displays a live-updating terminal summary of newly ingested data.

## Requirements

### Requirement: Watch command polls Dynatrace for ingested data

The system SHALL provide a `dtwiz watch` command that polls the Dynatrace DQL API every 5 seconds and displays a live-updating terminal summary of newly ingested data since the watch started.

#### Scenario: User runs watch command standalone

- **WHEN** user runs `dtwiz watch` with valid environment and platform token
- **THEN** the system polls Dynatrace every 5 seconds and displays counts and details for Services, Hosts, Kubernetes, Cloud, Relationships, Logs, Requests, and Exceptions

#### Scenario: Watch starts after successful install

- **WHEN** an installer (oneagent, kubernetes, docker, otel, aws) completes successfully
- **THEN** the system automatically starts the ingest watch to show data flowing in

#### Scenario: Watch does not start after cancelled install

- **WHEN** the user selects `n` on the install confirmation prompt for any installer (oneagent, kubernetes, docker, otel, otel-collector, otel-python, otel-node, otel-java, aws, aws-lambda, demo)
- **THEN** the installer returns `ErrInstallCancelled` and exits cleanly
- **AND** the command layer treats `ErrInstallCancelled` as a non-error exit
- **AND** the system does not start ingest watch

#### Scenario: Missing platform token

- **WHEN** user runs `dtwiz watch` without a platform token configured
- **THEN** the system prints an error message and exits without polling

### Requirement: Live in-place terminal rendering

The system SHALL use ANSI cursor movement to update the display in-place without scrolling, refreshing every 5 seconds with an elapsed time counter.

#### Scenario: TTY terminal output

- **WHEN** stdout is a TTY
- **THEN** the system uses cursor-up ANSI sequences to overwrite previous output each cycle

#### Scenario: Non-TTY output (piped or redirected)

- **WHEN** stdout is not a TTY
- **THEN** the system falls back to append-only output without ANSI cursor movement

### Requirement: Eight data sections with deep links

The system SHALL display eight data sections, each showing counts, details, and a deep link to the relevant Dynatrace app once data arrives.

#### Scenario: Services section with data

- **WHEN** Dynatrace returns service entities
- **THEN** the system displays section "Services" with count, up to 5 service names, "+N more" if needed, and a link to the services explorer

#### Scenario: Hosts section with data

- **WHEN** Dynatrace returns regular host or OpenTelemetry host entities
- **THEN** the system displays section "Hosts" with a combined host count
- **AND** regular host and OpenTelemetry host entries are listed together under "Hosts"
- **AND** each listed host has a link to that host's detail page

#### Scenario: Cloud section with data

- **WHEN** Dynatrace returns AWS\_\*, AZURE\_\*, or GCP\_\* entity types
- **THEN** the system displays section "Cloud" with total count, top 5 types by count with humanized names, and a link to the clouds app

#### Scenario: Kubernetes section with data

- **WHEN** Dynatrace returns K8S\_\* or CONTAINER entity types
- **THEN** the system displays section "Kubernetes" with total count, top 5 types by count with humanized names, and a link to the kubernetes app

#### Scenario: Relationships section with data

- **WHEN** Dynatrace returns smartscape edges
- **THEN** the system displays "Relationships" with a count and a link to the smartscape view

#### Scenario: Logs section with data

- **WHEN** Dynatrace returns log records
- **THEN** the system displays "Logs" with total count, breakdown by log level (info/warn/error), and a link to the logs app

#### Scenario: Requests section with data

- **WHEN** Dynatrace returns span records for root spans
- **THEN** the system displays "Requests" with total count, successful vs failed breakdown, and a link to distributed tracing

#### Scenario: Exceptions section with data

- **WHEN** Dynatrace returns spans with exception events
- **THEN** the system displays "Exceptions" with count and a link to the exceptions explorer

#### Scenario: Section order

- **WHEN** the watch display renders
- **THEN** the sections appear in this order: Services, Hosts, Kubernetes, Cloud, Relationships, Logs, Requests, Exceptions

#### Scenario: Section with no data yet

- **WHEN** a data section has no results
- **THEN** the system displays the section name with "waiting..." in dim/gray text and no link

### Requirement: QuickStart link always visible

The system SHALL always display a prominent QuickStart link at the bottom of the output, visually separated with horizontal rules and rendered in the CLI highlight color (magenta bold).

#### Scenario: QuickStart link rendering

- **WHEN** the watch display renders
- **THEN** the bottom shows a magenta bold section with "See all your data and findings in Dynatrace QuickStart" preceded by a pointing finger emoji and a link to the QuickStart app

### Requirement: Load generation hint

The system SHALL display a hint telling users to generate load on their system to see data appear.

#### Scenario: Hint displayed below header

- **WHEN** the watch display renders
- **THEN** a dim/gray line reads "Generate some load on your system to see data appear." below the header

### Requirement: Elapsed time display

The system SHALL display elapsed time since the watch started in the header line.

#### Scenario: Elapsed time formatting

- **WHEN** the watch has been running for some time
- **THEN** the header shows "Watching for new data in Dynatrace... (elapsed: Xm Ys)"

### Requirement: Watch command polls Dynatrace for ingested data

The system SHALL exit the watch after 10 minutes of continuous running and prompt the user to continue. If the user confirms, the timer resets and in-place rendering resumes. If the user declines or the session is non-TTY, the command exits cleanly.

#### Scenario: 10-minute timeout on TTY

- **GIVEN** the watch has been running for 10 minutes on a TTY terminal
- **WHEN** the timeout fires
- **THEN** the system prints "Continue watching? [Y/n]" inline without clearing the current display
- **AND** pressing y (or Enter) resets the timer and resumes in-place polling
- **AND** pressing n exits the command cleanly

#### Scenario: 10-minute timeout on non-TTY

- **GIVEN** the watch has been running for 10 minutes
- **AND** stdout is not a TTY (piped or redirected)
- **WHEN** the timeout fires
- **THEN** the command exits automatically without prompting

#### Scenario: In-place rendering continues after user presses y

- **GIVEN** the user pressed y at the continue prompt
- **WHEN** the next poll cycle completes
- **THEN** the display overwrites the previous frame in place (no fresh append below the prompt)

### Requirement: Logs query two-phase optimization

The system SHALL use a cheap probe query for Logs until the first log record is detected, then switch to the full summarize query to avoid expensive full scans on an empty dataset.

#### Scenario: Logs probe phase — no data yet

- **GIVEN** no log records have been ingested since the watch started
- **WHEN** the watch polls
- **THEN** the Logs section shows "waiting..."
- **AND** the system runs `fetch logs, from:X | limit 1` (not the full summarize)

#### Scenario: Logs probe phase — first log detected

- **GIVEN** the probe query returns at least one record
- **WHEN** the watch transitions to the metrics phase
- **THEN** the Logs section shows "Logs ingested"
- **AND** subsequent polls use `fetch logs, from:X | summarize count=count(), by:{loglevel}`

#### Scenario: Logs metrics phase — counts available

- **GIVEN** the system is in the Logs metrics phase
- **WHEN** the summarize query returns count > 0
- **THEN** the Logs section shows total count and per-level breakdown (info/warn/error) as before

### Requirement: Requests query two-phase optimization

The system SHALL use a cheap probe query for Requests until the first root span is detected, then switch to the full summarize query.

#### Scenario: Requests probe phase — no data yet

- **GIVEN** no spans have been ingested since the watch started
- **WHEN** the watch polls
- **THEN** the Requests section shows "waiting..."
- **AND** the system runs `fetch spans, from:X | filter request.is_root_span == true | limit 1`

#### Scenario: Requests probe phase — first span detected

- **GIVEN** the probe query returns at least one record
- **WHEN** the watch transitions to the metrics phase
- **THEN** the Requests section shows "Requests ingested"
- **AND** subsequent polls use `fetch spans, from:X | filter request.is_root_span == true | summarize failed=countIf(request.is_failed == true), success=countIf(request.is_failed != true)`

#### Scenario: Requests metrics phase — counts available

- **GIVEN** the system is in the Requests metrics phase
- **WHEN** the summarize query returns count > 0
- **THEN** the Requests section shows total count and success/failed breakdown as before

### Requirement: Standalone watch can exit on first data

The `dtwiz watch` command SHALL accept an `--exit-on-data` flag. With the flag, the watch SHALL end on its own after the first poll that finds data in any of the eight data sections, and SHALL exit with code `0`. Without the flag, the watch SHALL keep running as before.

#### Scenario: Data arrives while watching with the flag

- **GIVEN** the user runs `dtwiz watch --exit-on-data`
- **AND** no data section had data on earlier polls
- **WHEN** a poll finds data in at least one data section
- **THEN** the system renders that poll's frame, including every section and the QuickStart link
- **AND** the frame does not show "Press Enter to continue or keep watching..."
- **AND** the command exits with code `0` without waiting for input

#### Scenario: Data already present on the first poll

- **GIVEN** the user runs `dtwiz watch --exit-on-data --from "now()-1h"`
- **AND** Dynatrace holds data for that time range
- **WHEN** the first poll completes
- **THEN** the system renders that frame and exits with code `0` without waiting for the next poll

#### Scenario: Flag on a non-TTY

- **GIVEN** stdout is not a TTY (piped or redirected)
- **AND** the user runs `dtwiz watch --exit-on-data`
- **WHEN** a poll finds data in at least one data section
- **THEN** the system prints that frame in the existing append-only format and exits with code `0`

#### Scenario: Enter still ends the watch early

- **GIVEN** the user runs `dtwiz watch --exit-on-data` on a TTY and no data has arrived yet
- **WHEN** the user presses Enter
- **THEN** the watch ends and the command exits with code `0`, as it does without the flag

#### Scenario: No flag

- **GIVEN** the user runs `dtwiz watch` without `--exit-on-data`
- **WHEN** a poll finds data in at least one data section
- **THEN** the watch keeps polling every 5 seconds until the user presses Enter or the 10-minute timeout ends it

### Requirement: Standalone watch with exit-on-data ends at the timeout without prompting

With `--exit-on-data`, when no data section has data by the 10-minute mark, `dtwiz watch` SHALL end without showing the "Continue watching? [Y/n]" prompt, on TTY and non-TTY output alike, and SHALL exit with code `0`.

#### Scenario: No data within 10 minutes on a TTY

- **GIVEN** the user runs `dtwiz watch --exit-on-data` on a TTY
- **AND** no data section has received data
- **WHEN** the watch reaches the 10-minute mark
- **THEN** the system does not print "Continue watching? [Y/n]" and does not read input
- **AND** the command exits with code `0`

#### Scenario: No data within 10 minutes on a non-TTY

- **GIVEN** the user runs `dtwiz watch --exit-on-data` with stdout not a TTY
- **AND** no data section has received data
- **WHEN** the watch reaches the 10-minute mark
- **THEN** the command exits with code `0`, as it does without the flag

#### Scenario: Flag combined with --from

- **GIVEN** the user runs `dtwiz watch --exit-on-data --from 2026-04-21T14:30:05Z`
- **WHEN** the watch polls
- **THEN** all queries use `2026-04-21T14:30:05Z` as their start time, as `--from` defines, and the exit-on-data behaviour applies unchanged

### Requirement: Post-install watches do not exit on first data

The watch that starts after a successful `install`, `update` or `setup` SHALL NOT end on its own when data arrives, whether or not `--yes` was passed. `--yes` SHALL only skip confirmation prompts.

#### Scenario: Install with --yes

- **GIVEN** the user runs `dtwiz install oneagent --yes`
- **AND** the install completes successfully
- **WHEN** the post-install watch finds data in a data section
- **THEN** the watch keeps polling until the user presses Enter or the 10-minute timeout ends it

#### Scenario: Setup

- **GIVEN** the user runs `dtwiz setup` and an install completes successfully
- **WHEN** the post-install watch finds data in a data section
- **THEN** the watch keeps polling until the user presses Enter or the 10-minute timeout ends it

### Requirement: Standalone per-language installs start the watch after a real run

`dtwiz install otel-python`, `otel-node`, `otel-java`, `otel-go` and `otel-dotnet` SHALL start the ingest watch after a successful run that was not a dry run. They SHALL NOT start it after a dry run, a declined confirmation, a skipped project selection or a failure. A declined or skipped install SHALL exit cleanly.

#### Scenario: Watch starts after a successful Go install

- **GIVEN** `dtwiz install otel-go --project ./orders-api --yes` instrumented the project successfully
- **WHEN** the installer returns
- **THEN** the ingest watch starts and polls Dynatrace for data since the command started

#### Scenario: Watch starts after a successful .NET install

- **GIVEN** `dtwiz install otel-dotnet --project ./billing-web --yes` instrumented the project successfully
- **WHEN** the installer returns
- **THEN** the ingest watch starts and polls Dynatrace for data since the command started

#### Scenario: Watch starts after a successful Node.js install

- **GIVEN** `dtwiz install otel-node` instrumented a project successfully
- **WHEN** the installer returns
- **THEN** the ingest watch starts and polls Dynatrace for data since the command started

#### Scenario: No watch after a dry run

- **WHEN** any of the five commands runs with `--dry-run`
- **THEN** no ingest watch starts

#### Scenario: No watch after a declined install

- **GIVEN** the confirmation prompt of `dtwiz install otel-go` or `dtwiz install otel-dotnet` is shown
- **WHEN** the user answers `n`
- **THEN** the command exits with exit code 0
- **AND** no ingest watch starts

#### Scenario: No watch after a failure

- **GIVEN** the installer of one of the five commands returns an error
- **WHEN** the command handler finishes
- **THEN** the error is returned to the user
- **AND** no ingest watch starts
