# Spec Delta

## ADDED Requirements

### Requirement: Project list shows target frameworks

The project selection SHALL show the target frameworks of a listed .NET project, read from its project files without checking installed runtimes, and SHALL say when none of its services can be instrumented automatically (.NET Framework, self-contained, or only frameworks below the supported minimum). A project whose framework cannot be read SHALL NOT be marked as unsupported.

#### Scenario: Framework below the minimum

- **GIVEN** a detected project whose only service targets `net8.0`
- **WHEN** the project selection is shown
- **THEN** its line shows `net8.0` and that it is not instrumented automatically and needs .NET 10 or newer

#### Scenario: Unreadable framework

- **GIVEN** a detected project whose framework cannot be read
- **WHEN** the project selection is shown
- **THEN** its line shows the framework as unknown and no not-supported marker

## MODIFIED Requirements

### Requirement: Service discovery from project files

For a selected .NET project the system SHALL find every runnable service: a project whose output is an executable, a web application or a worker service. Projects listed in a solution file are used when the solution lists them and they lie inside the project directory; otherwise project files are searched up to 5 directory levels below the project directory. Libraries, test projects, mobile client apps, Aspire AppHosts and projects in ignored directories SHALL NOT be services.

#### Scenario: Web application

- **GIVEN** a project file using the web SDK
- **WHEN** services are discovered
- **THEN** it is found as a service

#### Scenario: Console application

- **GIVEN** a project file declaring an executable output type
- **WHEN** services are discovered
- **THEN** it is found as a service

#### Scenario: Worker service

- **GIVEN** a project file using the worker SDK
- **WHEN** services are discovered
- **THEN** it is found as a service

#### Scenario: Library and test project

- **GIVEN** a solution with a class library and a test project
- **WHEN** services are discovered
- **THEN** neither is found as a service

#### Scenario: Executable test project

- **GIVEN** a project with an executable output type that references a test framework package (for example `xunit.v3`) but not `Microsoft.NET.Test.Sdk`
- **WHEN** services are discovered
- **THEN** it is not found as a service

#### Scenario: Mobile client app

- **GIVEN** a project that uses MAUI or targets `net*-android`, `net*-ios` or `net*-maccatalyst`
- **WHEN** services are discovered
- **THEN** it is not found as a service

#### Scenario: Aspire AppHost

- **GIVEN** a project that references `Aspire.Hosting.AppHost`
- **WHEN** services are discovered
- **THEN** it is not found as a service

#### Scenario: Solution file written on another operating system

- **GIVEN** a solution file that lists its projects with Windows-style path separators
- **WHEN** services are discovered on Linux or macOS
- **THEN** the listed projects are found

#### Scenario: Solution member outside the project directory

- **GIVEN** a solution file that lists a project outside the solution's directory
- **WHEN** services are discovered
- **THEN** that project is not included

#### Scenario: Solution without readable members

- **GIVEN** a solution file whose project list cannot be read
- **WHEN** services are discovered
- **THEN** project files below the directory are searched instead
- **AND** detection does not fail

#### Scenario: No runnable service

- **GIVEN** a .NET project consisting only of libraries
- **WHEN** it is selected for instrumentation
- **THEN** the system reports that no service was found and nothing is changed
