# Spec Delta

## REMOVED Requirements

### Requirement: Detection is gated by the .NET feature flag

**Reason**: The `DTWIZ_DOTNET_OTEL` flag is removed, so detection is no longer conditional.
**Migration**: Replaced by "Detection needs no feature flag" below.

## ADDED Requirements

### Requirement: Detection needs no feature flag

The system SHALL detect .NET projects without any feature flag. `.NET` is not offered in the list of languages without automatic detection, because .NET projects are detected.

#### Scenario: Project listed

- **GIVEN** the scan scope contains a directory with a `.csproj` file
- **WHEN** `dtwiz install otel` scans for projects
- **THEN** the directory is listed as a .NET project

#### Scenario: Removed flag is not accepted

- **WHEN** the user runs `dtwiz setup --dotnet-otel`
- **THEN** the command fails with an unknown-flag error

## MODIFIED Requirements

### Requirement: .NET project selection by path

When the user passes `--project <path>` and the directory contains a solution or project file, the system SHALL treat it as a .NET project without scanning, provided no other runtime's markers take precedence under the existing precedence rules.

#### Scenario: Explicit .NET project path

- **GIVEN** `./api` contains `Api.csproj` and no other runtime's markers
- **WHEN** `dtwiz install otel --project ./api` runs
- **THEN** the .NET flow starts for that project

#### Scenario: Other runtime markers present

- **GIVEN** `./web` contains both `package.json` and a `.csproj`
- **WHEN** `dtwiz install otel --project ./web` runs
- **THEN** the project is handled as before this change, as a Node.js project

### Requirement: Selection and outcome in step 1

A .NET project SHALL be listed in the project selection together with other runtimes, labelled as .NET, with its path, the files that identified it and any running PIDs. Selecting it SHALL show the discovered services with their target framework and any not-supported flags, and SHALL end in the manual-steps outcome with the Dynatrace .NET walkthrough. Nothing SHALL be installed, stopped or started.

#### Scenario: Project listed with PIDs

- **GIVEN** a detected .NET project that has a running application
- **WHEN** the project selection is shown
- **THEN** the project appears with the label .NET and `← PIDs: <pid>`

#### Scenario: Selecting a project

- **GIVEN** the user selects a .NET project with two services, one targeting `net8.0` and one flagged .NET Framework
- **WHEN** the selection is confirmed
- **THEN** both services are shown with their frameworks
- **AND** the .NET Framework service is marked not supported yet
- **AND** the walkthrough link is shown

#### Scenario: No side effects

- **GIVEN** a .NET project with a running instance is selected
- **WHEN** the step-1 outcome is shown
- **THEN** the running process keeps running
- **AND** no file is created or changed
