# dotnet-otel-uninstall Specification

## Purpose

Define how `dtwiz uninstall otel` finds, previews and removes everything dtwiz added to the machine for .NET OpenTelemetry auto-instrumentation: the instrumentation, the service logs, the launch record and the services dtwiz launched.

## Requirements

### Requirement: .NET cleanup is part of the otel uninstall

.NET cleanup SHALL run as part of `dtwiz uninstall otel` only when the `DTWIZ_DOTNET_OTEL` feature flag is enabled, and SHALL use the same preview, confirmation, `--dry-run` and `--yes` behavior as the other runtimes. When nothing .NET-related is found, no .NET section SHALL be shown. When the flag is off, `dtwiz uninstall otel` SHALL behave as it does without .NET support.

#### Scenario: Artifacts exist

- **GIVEN** the flag is enabled and dtwiz installed the .NET instrumentation earlier
- **WHEN** `dtwiz uninstall otel` runs
- **THEN** the .NET section is shown in the preview before the confirmation

#### Scenario: Flag is off

- **GIVEN** `DTWIZ_DOTNET_OTEL` is not set and .NET artifacts exist
- **WHEN** `dtwiz uninstall otel` runs
- **THEN** no .NET section is shown
- **AND** no .NET file is removed and no launched service is stopped
- **AND** the artifacts are removable once the flag is enabled again

#### Scenario: Nothing from .NET

- **GIVEN** the flag is enabled and dtwiz never installed .NET instrumentation on this machine
- **WHEN** `dtwiz uninstall otel` runs
- **THEN** no .NET section is shown
- **AND** the nothing-to-remove message is shown when nothing else is found either

#### Scenario: Dry run

- **GIVEN** .NET artifacts and launched services exist
- **WHEN** `dtwiz uninstall otel --dry-run` runs
- **THEN** the section lists what would be stopped and removed
- **AND** no process is stopped and no file is removed

### Requirement: Everything dtwiz added for .NET is removed

On confirmation the system SHALL remove the .NET instrumentation directory, the .NET service log directory (including the instrumentation's own logs) and dtwiz's record of launched services. The preview SHALL list each of them by path. A path that is already absent SHALL be skipped silently. A parent directory shared with other runtimes SHALL be removed only when it is empty afterwards.

#### Scenario: Instrumentation and logs

- **GIVEN** the instrumentation directory and the log directory exist
- **WHEN** the uninstall is confirmed
- **THEN** both directories are removed with their content
- **AND** each removal is reported

#### Scenario: Only logs remain

- **GIVEN** the instrumentation directory was deleted by hand and the log directory remains
- **WHEN** the uninstall is confirmed
- **THEN** the log directory is removed and the missing directory is not reported as an error

#### Scenario: Shared parent directory

- **GIVEN** the directory that holds the .NET directories also holds files of other runtimes
- **WHEN** the .NET directories are removed
- **THEN** the other files stay in place

#### Scenario: Removal fails

- **GIVEN** a directory cannot be removed (for example a file in it is locked on Windows)
- **WHEN** the uninstall is confirmed
- **THEN** a warning names the path and the reason
- **AND** the remaining removals still run

### Requirement: Services launched by dtwiz are stopped

Before removing the instrumentation, the system SHALL find the running processes of services that dtwiz launched, list them in the preview with their PID and service name, and stop them on confirmation.

#### Scenario: Launched service running

- **GIVEN** dtwiz launched a service and it is still running
- **WHEN** the uninstall is confirmed
- **THEN** the service is stopped before the instrumentation directory is removed

#### Scenario: Launched service already exited

- **GIVEN** a launched service is no longer running
- **WHEN** the uninstall runs
- **THEN** it is not listed and nothing is reported for it

#### Scenario: A process cannot be stopped

- **GIVEN** a listed process cannot be stopped
- **WHEN** the uninstall is confirmed
- **THEN** a warning names the PID
- **AND** the directories are still removed

### Requirement: Only processes dtwiz started are stopped

A process SHALL be treated as launched by dtwiz only when both its process ID and its start time match a record written at launch. Services dtwiz did not launch, processes the user started (including from the same library), other .NET processes and dtwiz itself SHALL NOT be stopped. When the start time of a process cannot be determined, that process SHALL NOT be stopped.

#### Scenario: Other .NET process of the same project

- **GIVEN** a .NET process the user started by hand from another library of the same project
- **WHEN** the uninstall runs
- **THEN** that process is not listed and not stopped

#### Scenario: User started the same library by hand

- **GIVEN** dtwiz launched a service from a library and later the user started a second process from the same library
- **WHEN** the uninstall runs
- **THEN** only the process dtwiz launched is listed and stopped
- **AND** the user's process keeps running

#### Scenario: Process ID reused

- **GIVEN** a launched service exited and its process ID now belongs to an unrelated process with a different start time
- **WHEN** the uninstall runs
- **THEN** that process is not listed and not stopped

#### Scenario: Start time unknown

- **GIVEN** the start time of a recorded process cannot be read
- **WHEN** the uninstall runs
- **THEN** that process is not stopped

### Requirement: The user's projects are not touched

The uninstall SHALL NOT modify or delete anything inside the user's .NET projects, including sources, project files, `bin/` and `obj/`, and SHALL NOT change the user's environment variables or shell profiles. dtwiz does not add any of those to a project.

#### Scenario: Built output

- **GIVEN** dtwiz built a service, leaving `bin/` and `obj/` in the project
- **WHEN** the uninstall is confirmed
- **THEN** the project directory is unchanged

### Requirement: Safe to run repeatedly

Running the uninstall again after a completed run SHALL change nothing and SHALL end with the nothing-to-remove outcome for .NET.

#### Scenario: Second run

- **GIVEN** a completed .NET uninstall
- **WHEN** `dtwiz uninstall otel` runs again
- **THEN** no .NET section is shown and no error is reported
