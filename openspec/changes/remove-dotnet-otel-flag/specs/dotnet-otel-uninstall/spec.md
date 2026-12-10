# Spec Delta

## REMOVED Requirements

### Requirement: .NET cleanup is part of the otel uninstall

**Reason**: The requirement was conditional on the `DTWIZ_DOTNET_OTEL` flag, which is removed.
**Migration**: Replaced by ".NET cleanup always runs as part of the otel uninstall" below.

## ADDED Requirements

### Requirement: .NET cleanup always runs as part of the otel uninstall

.NET cleanup SHALL run as part of `dtwiz uninstall otel` and SHALL use the same preview, confirmation, `--dry-run` and `--yes` behavior as the other runtimes. When nothing .NET-related is found, no .NET section SHALL be shown.

#### Scenario: Artifacts exist

- **GIVEN** dtwiz installed the .NET instrumentation earlier
- **WHEN** `dtwiz uninstall otel` runs
- **THEN** the .NET section is shown in the preview before the confirmation

#### Scenario: Nothing from .NET

- **GIVEN** dtwiz never installed .NET instrumentation on this machine
- **WHEN** `dtwiz uninstall otel` runs
- **THEN** no .NET section is shown
- **AND** the nothing-to-remove message is shown when nothing else is found either

#### Scenario: Dry run

- **GIVEN** .NET artifacts and launched services exist
- **WHEN** `dtwiz uninstall otel --dry-run` runs
- **THEN** the section lists what would be stopped and removed
- **AND** no process is stopped and no file is removed
