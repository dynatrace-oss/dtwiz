# Spec Delta

## MODIFIED Requirements

### Requirement: Outcome after launch

When at least one service was launched, the outcome SHALL NOT say that automatic launch is not available. Manual steps (see `dotnet-instrumentation-plan` "Manual steps content") SHALL be shown once in the run output, as a step of the install summary, only for services not instrumented automatically. After the services started, the command SHALL tell the user to send requests to them and SHALL finish with the ingest watch, whose footer reminds of the open steps as specified in `otel-install-summary`.

#### Scenario: Everything instrumented

- **GIVEN** every service of the project was launched
- **WHEN** the command ends
- **THEN** no manual-steps outcome and no walkthrough link are shown
- **AND** the ingest watch runs without a reminder in its footer

#### Scenario: Some services not supported

- **GIVEN** one service was launched and another was skipped as not supported
- **WHEN** the command ends
- **THEN** the summary step names the skipped service with its reason
- **AND** the walkthrough link is shown once in the run output, for that service
- **AND** the watch footer repeats the link in its reminder

#### Scenario: Dry run

- **GIVEN** `--dry-run` is set
- **WHEN** the plan preview has been shown
- **THEN** nothing is stopped, built or launched and no log file is created

#### Scenario: Declined confirmation

- **GIVEN** the preview is shown
- **WHEN** the user declines
- **THEN** nothing is installed, stopped, built or launched
- **AND** the command exits without an error
