# Spec Delta

## ADDED Requirements

### Requirement: Go and .NET standalone subcommands have fixed abbreviations

The subcommands `otel-go` and `otel-dotnet` SHALL be abbreviated to fixed four-letter codes in self-monitoring events, alongside the existing subcommand abbreviations.

#### Scenario: Go and .NET subcommand abbreviations

- **WHEN** `dtwiz install otel-go` or `dtwiz install otel-dotnet` is invoked
- **THEN** the subcommand is encoded as `otlg` and `otld` respectively

#### Scenario: Existing abbreviations unchanged

- **WHEN** `dtwiz install otel-python`, `otel-node`, `otel-java` or `otel-collector` is invoked
- **THEN** the subcommand is still encoded as `otlp`, `otln`, `otlj` and `otlc` respectively
