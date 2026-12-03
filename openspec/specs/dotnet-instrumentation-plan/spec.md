# dotnet-instrumentation-plan Specification

## Purpose

Define step 2 of .NET OpenTelemetry auto-instrumentation: the prerequisite check, the plan shown for a selected .NET project, and the preview, confirmation and execution flow that follows. Detection is specified in `dotnet-project-detection`; installing the instrumentation is specified in `dotnet-instrumentation-install`.

## Requirements

### Requirement: Plan is offered for a selected .NET project

While the `DTWIZ_DOTNET_OTEL` flag is enabled, selecting a detected .NET project SHALL build an instrumentation plan for it and offer that plan through the same preview and confirmation flow as the other runtimes. With the flag off, nothing .NET-specific SHALL appear.

#### Scenario: Flag on, project selected

- **GIVEN** `DTWIZ_DOTNET_OTEL=true`
- **AND** a detected .NET project with one runnable service
- **WHEN** the user selects the project
- **THEN** a plan preview for that project is shown instead of the step-1 manual-steps outcome

#### Scenario: Flag off

- **GIVEN** the flag is not enabled
- **WHEN** `dtwiz install otel` runs in a directory containing a .NET project
- **THEN** no .NET plan is built and behavior is unchanged

### Requirement: Prerequisite check

Before showing the plan, the system SHALL check that the `dotnet` command is available and that, for each supported service, an installed .NET runtime of exactly the service's target framework major version is present, because a newer major version does not run an older application by default and dtwiz does not change that. A failed check SHALL end in the manual-steps outcome with an actionable message and SHALL NOT download or change anything.

#### Scenario: dotnet missing

- **GIVEN** `dotnet` is not on the executable search path
- **WHEN** the plan is built
- **THEN** the user is told that .NET is required and where to get it
- **AND** the manual-steps outcome with the Dynatrace .NET walkthrough is offered
- **AND** nothing is downloaded

#### Scenario: Runtime for the target framework missing

- **GIVEN** a service targets `net8.0`
- **AND** no .NET 8 runtime is installed
- **WHEN** the plan is built
- **THEN** the service is marked "requires .NET 8 runtime, not installed"
- **AND** it is not part of the actions of the plan

#### Scenario: Only a newer runtime is installed

- **GIVEN** a service targets `net6.0`
- **AND** only a .NET 8 runtime is installed
- **WHEN** the plan is built
- **THEN** the service is marked "requires .NET 6 runtime, not installed (found .NET 8)"
- **AND** it is not part of the actions of the plan

#### Scenario: Unknown target framework

- **GIVEN** a service whose target framework could not be read from its project file
- **WHEN** the plan is built
- **THEN** the service is planned and not blocked, because the framework may be defined where dtwiz does not read
- **AND** the preview shows the note on the service's launch line, saying that the runtime version was not checked and that a runtime older than the supported minimum starts without telemetry

#### Scenario: Prerequisites met

- **GIVEN** `dotnet` is available and the runtime for each service's target framework is installed
- **WHEN** the plan is built
- **THEN** no prerequisite warning is shown

### Requirement: Plan lists the steps and how each service is instrumented

The preview SHALL list, in this order and as commands or short steps: download (or reuse) and verify the instrumentation, stop the project's running processes, build the services that need it, and launch each service that can be instrumented with its service name. The activation environment SHALL be shown once for all services. Services that cannot be instrumented SHALL be named with their reason and no launch step. Other explanations SHALL be left out.

#### Scenario: Two services with running processes

- **GIVEN** a project with services `Frontend` and `Order` and two running processes of it
- **WHEN** the plan preview is shown
- **THEN** it lists downloading and verifying the instrumentation with its install location
- **AND** then stopping those processes
- **AND** then the build steps, if any
- **AND** then one launch command per service together with the service name that service will report
- **AND** the activation environment appears once, not per service

#### Scenario: Stop comes after verification and before the build

- **GIVEN** a service that needs a build and has a running process
- **WHEN** the plan preview is shown
- **THEN** the stop step is listed after verification and before the build step

#### Scenario: Mixed supported and unsupported services

- **GIVEN** a project with a `net8.0` web service and a service targeting `net48`
- **WHEN** the plan preview is shown
- **THEN** the web service has a launch step
- **AND** the `net48` service is named as skipped with the reason and has no launch step

#### Scenario: No running processes

- **GIVEN** no process of the project is running
- **WHEN** the plan preview is shown
- **THEN** no stop step is listed

#### Scenario: Instrumentation already installed

- **GIVEN** a usable instrumentation installation exists in the dtwiz directory
- **WHEN** the plan preview is shown
- **THEN** a single step says the installed version in that directory is used
- **AND** no download or verification step is listed

#### Scenario: Instrumentation not installed

- **GIVEN** no installation exists
- **WHEN** the plan preview is shown
- **THEN** the download step names the archive for this platform and the directory it is installed to
- **AND** a verification step follows it

### Requirement: Services are built only when needed

A service SHALL be built only when it has no usable built library or when its sources are newer than that library. A built library is usable when it lies in the project's build output (`bin/` or the artifacts output directory) for one of the service's target frameworks and its runtime configuration file is beside it. The build SHALL run without the instrumentation environment. The launch step SHALL use the existing library when no build is needed.

#### Scenario: Existing build is reused

- **GIVEN** a service whose built library exists and no source of the project is newer
- **WHEN** the plan preview is shown
- **THEN** the service has no build step
- **AND** its launch step uses the existing library and says it is an existing build

#### Scenario: No build yet

- **GIVEN** a service without a built library
- **WHEN** the plan preview is shown
- **THEN** a build step is listed for it
- **AND** its launch step names the library the build produces

#### Scenario: Sources changed since the last build

- **GIVEN** a service whose built library exists but a source file of the project is newer
- **WHEN** the plan preview is shown
- **THEN** a build step is listed for it and says that sources changed since the last build

#### Scenario: Several build configurations

- **GIVEN** built libraries exist in more than one configuration
- **WHEN** the plan is built
- **THEN** the most recently built one is used

#### Scenario: Incomplete build output

- **GIVEN** a built library without its runtime configuration file
- **WHEN** the plan is built
- **THEN** the service is treated as not built

#### Scenario: Build without instrumentation

- **GIVEN** a build step is listed
- **WHEN** the plan preview is shown
- **THEN** the build is labelled as running without instrumentation

### Requirement: Nothing supported means manual steps

When no service of the selected project can be instrumented, the system SHALL NOT offer the install action and SHALL end in the manual-steps outcome, naming the reason per service.

#### Scenario: All services unsupported

- **GIVEN** every service of the project is self-contained or targets .NET Framework
- **WHEN** the project is selected
- **THEN** the services are listed with their reasons
- **AND** the manual-steps outcome is shown
- **AND** nothing is downloaded

#### Scenario: Library-only project

- **GIVEN** a project without any runnable service
- **WHEN** the project is selected
- **THEN** the user is told no runnable .NET service was found
- **AND** the manual-steps outcome is shown

### Requirement: Preview without side effects

Showing the plan SHALL NOT download, extract, write, stop or start anything. The preview SHALL be compact, and no credential SHALL appear in it in clear text.

#### Scenario: Preview only

- **GIVEN** a plan is built
- **WHEN** the preview is displayed
- **THEN** no file is created or changed and no process is stopped or started

#### Scenario: Dry run

- **GIVEN** `--dry-run` is set
- **WHEN** the plan preview has been shown
- **THEN** the command ends without the confirmation prompt, without downloading and without changing anything

### Requirement: Confirmation before execution

The system SHALL ask for confirmation after the preview, defaulting to yes. `--yes` SHALL skip the prompt. A declined confirmation SHALL exit cleanly without changes.

#### Scenario: Confirmed

- **GIVEN** the preview is shown
- **WHEN** the user confirms or presses Enter
- **THEN** the plan is executed

#### Scenario: Declined

- **GIVEN** the preview is shown
- **WHEN** the user declines
- **THEN** nothing is downloaded, extracted, stopped or started
- **AND** the command exits without an error

#### Scenario: Auto-confirm

- **GIVEN** `--yes` is set
- **WHEN** the preview has been shown
- **THEN** the plan runs without a prompt

### Requirement: Supported .NET version

A service SHALL be planned only when it targets a .NET version the upstream instrumentation supports: .NET 10 or newer for the current release. A service below that minimum SHALL be reported with its reason and SHALL NOT be launched, because the instrumentation would not attach and the service would run without telemetry. The minimum is revisited whenever dtwiz is released and whenever the upstream release notes change it.

#### Scenario: Target framework below the instrumentation's minimum

- **GIVEN** a service targets `net8.0`
- **AND** a .NET 8 runtime is installed
- **WHEN** the plan is built
- **THEN** the service is marked "targets .NET 8, the instrumentation needs .NET 10 or newer"
- **AND** it is not part of the actions of the plan
- **AND** it is not launched, because the instrumentation would not attach and the service would run without telemetry

#### Scenario: Multi-target service with one supported framework

- **GIVEN** a service targets `net8.0` and `net10.0`
- **AND** a .NET 10 runtime is installed
- **WHEN** the plan is built
- **THEN** the service is planned and only `net10.0` is required

### Requirement: Preview states what the launch implies

When a service is to be launched, the preview SHALL say that every listed service is launched whether or not it is running, name the directory that receives the output of the services and of the instrumentation, and say in the stop line that `dotnet run|watch` parents are stopped with their services. The note about launch profiles is specified in `dotnet-instrumentation-launch`.

#### Scenario: Launch implies more than the list shows

- **GIVEN** a plan with at least one service to launch
- **WHEN** the plan preview is shown
- **THEN** a line says every listed service is launched, whether or not it is running now
- **AND** a line names the directory that receives the output of the services and of the instrumentation
- **AND** the stop line says that `dotnet run|watch` parents are stopped too

#### Scenario: Nothing to launch

- **GIVEN** no service can be instrumented
- **WHEN** the plan preview is shown
- **THEN** neither the launch-all line nor the output directory is shown

### Requirement: Aspire apps mean manual steps

When the selected project contains an Aspire AppHost, the system SHALL NOT instrument or launch its services individually and SHALL end in the manual-steps outcome, saying that the AppHost starts the services and that it has to be started with the instrumentation environment.

#### Scenario: Project with an AppHost

- **GIVEN** a project with an AppHost and two services
- **WHEN** the plan is built
- **THEN** no service is instrumented
- **AND** the reason names the AppHost and says the services are started by it

### Requirement: Outcome of executing the plan

Executing the plan SHALL install the instrumentation as specified in `dotnet-instrumentation-install` and SHALL then stop, build and launch the services as specified in `dotnet-instrumentation-launch`. Nothing SHALL be stopped, built or launched when the installation fails, and the project SHALL NOT be modified.

#### Scenario: Install succeeded

- **GIVEN** the installation completed
- **WHEN** execution continues
- **THEN** the user sees where the instrumentation was installed
- **AND** the services are stopped, built and launched as specified in `dotnet-instrumentation-launch`

#### Scenario: Install failed

- **GIVEN** installation fails
- **WHEN** execution ends
- **THEN** the command returns an error naming the failed stage
- **AND** the project and running processes are unchanged

#### Scenario: Interrupted during the installation

- **GIVEN** the user presses Ctrl+C during the installation
- **WHEN** the interruption is handled
- **THEN** the operation stops promptly
- **AND** no partially installed instrumentation is left behind
- **AND** no process has been stopped

### Requirement: Manual steps content

The manual steps SHALL say that the project, or the listed services, can't be instrumented automatically and why; then show the walkthrough link introduced by "For manual instrumentation follow:"; then the exporter environment for the local collector: the OTLP endpoint, the HTTP protobuf protocol and delta metrics temporality. They SHALL NOT include the `OTEL_*_EXPORTER` variables, which only the automatic instrumentation reads, activation variables, a service name or a Dynatrace token.

#### Scenario: Nothing can be instrumented

- **GIVEN** every service of the project is skipped, for example because it targets .NET 8
- **WHEN** the plan preview is shown and the plan is executed
- **THEN** the preview names each service with its reason and says the application is not instrumented automatically
- **AND** the outcome says the project can't be instrumented automatically and lists each service with its reason
- **AND** the walkthrough link and the exporter environment for the local collector follow

#### Scenario: Only some services are skipped

- **GIVEN** one service is launched and another is skipped
- **WHEN** the plan is executed
- **THEN** the outcome does not call the whole project non-instrumentable
- **AND** the manual steps follow the services that are skipped

#### Scenario: No credential in the manual steps

- **GIVEN** manual steps are printed
- **WHEN** their content is inspected
- **THEN** it contains no token, no activation variable and no service name

### Requirement: Preview names services left to manual steps

The plan preview SHALL name each service that is not instrumented automatically with its reason, and SHALL say that such services are not built or launched and that manual steps follow the run.

#### Scenario: Some services are skipped

- **GIVEN** one service is launched and another is skipped
- **WHEN** the plan preview is shown
- **THEN** the skipped service is named with its reason
- **AND** a line says that services that are not instrumented automatically are not built or launched and that manual steps follow the run

### Requirement: Walkthrough link for manual steps

The manual-steps outcome SHALL show "Instrument your .NET app" as a link to the Dynatrace .NET walkthrough, introduced by "For manual instrumentation follow:", after the reason of a manual plan and after the services that are not instrumented automatically. It SHALL NOT be shown when every service was launched. Where the terminal cannot show links, the address SHALL be shown below the text. The link SHALL be shown once in the flow.

#### Scenario: After services that are not instrumented automatically

- **GIVEN** the plan launched some services and skipped others as not supported
- **WHEN** execution ends
- **THEN** the skipped services are named with their reasons
- **AND** "Instrument your .NET app" follows, as a link to the walkthrough

#### Scenario: Terminal without link support

- **GIVEN** the terminal cannot show links
- **WHEN** the outcome is shown
- **THEN** the walkthrough address is shown on the line below "Instrument your .NET app"

#### Scenario: After a manual plan

- **GIVEN** nothing can be instrumented automatically
- **WHEN** execution ends
- **THEN** the reason is followed by the same link

#### Scenario: Not repeated

- **GIVEN** the walkthrough link was shown
- **WHEN** the ingest watch ends its output
- **THEN** the link is not shown again
