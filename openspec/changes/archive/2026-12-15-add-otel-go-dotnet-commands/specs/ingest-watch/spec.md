# Spec Delta

## ADDED Requirements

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
