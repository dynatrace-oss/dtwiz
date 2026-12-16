# Spec Delta

## REMOVED Requirements

### Requirement: .NET instrumentation is gated by a feature flag

**Reason**: .NET OpenTelemetry instrumentation is generally available, so the `DTWIZ_DOTNET_OTEL` flag is removed.
**Migration**: Replaced by ".NET instrumentation is generally available" below.

## ADDED Requirements

### Requirement: .NET instrumentation is generally available

.NET OpenTelemetry behavior SHALL be available without any feature flag, like the other runtimes. There SHALL be no `--dotnet-otel` CLI flag and no `DTWIZ_DOTNET_OTEL` environment variable.

#### Scenario: No flag needed

- **WHEN** `dtwiz install otel` or `dtwiz setup` runs in a directory containing a .NET project
- **THEN** the project is offered according to the `dotnet-project-detection` capability

#### Scenario: Removed flag is rejected

- **WHEN** the user runs `dtwiz install otel --dotnet-otel`
- **THEN** the command fails with an unknown-flag error
- **AND** `DTWIZ_DOTNET_OTEL=true` has no effect on any command
