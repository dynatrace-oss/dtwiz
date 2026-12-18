# dotnet-instrumentation-launch Specification

## Purpose

Define step 4 of .NET OpenTelemetry auto-instrumentation: after the plan is confirmed and the instrumentation is installed, dtwiz stops the project's running services, builds what needs building and launches every supported service with the instrumentation active. Detection, the plan preview and installation are specified in `dotnet-project-detection`, `dotnet-instrumentation-plan` and `dotnet-instrumentation-install`.

## Requirements

### Requirement: Execution order after confirmation

After confirmation the system SHALL install or reuse the instrumentation, then stop the project's running processes, then build the services that need it, then launch the instrumented services, in that order. A step SHALL NOT start before the previous one has finished. Nothing SHALL be stopped, built or launched before the installation has succeeded.

#### Scenario: Normal run

- **GIVEN** a confirmed plan with two supported services, one of them running and one needing a build
- **WHEN** the plan is executed
- **THEN** the instrumentation is installed or reused first
- **AND** the running process is stopped next
- **AND** the build runs after that
- **AND** both services are launched last

#### Scenario: Installation fails

- **GIVEN** the installation of the instrumentation fails
- **WHEN** the plan is executed
- **THEN** no process is stopped, no service is built and none is launched

### Requirement: Running processes of the project are stopped

The system SHALL stop the running processes that were matched to the selected project when the plan was built: `dotnet run`, `dotnet watch`, `dotnet <app>.dll` and application-host executables. A `dotnet watch` or `dotnet run` process that supervises a stopped service SHALL be stopped as well, so it cannot restart the service or keep running without it. Processes that are not matched to the project SHALL NOT be stopped, and dtwiz itself SHALL NOT be stopped.

#### Scenario: Application host

- **GIVEN** a running application-host executable of the project
- **WHEN** the plan is executed
- **THEN** that process is stopped before the build and the launch

#### Scenario: Supervisor of a service

- **GIVEN** a service running under `dotnet watch`
- **WHEN** the plan is executed
- **THEN** the service and its `dotnet watch` supervisor are both stopped
- **AND** no stopped service is restarted by its supervisor

#### Scenario: Service started with dotnet run

- **GIVEN** a service started with `dotnet run`, which runs as a parent `dotnet run` process and a child application
- **WHEN** the plan is executed
- **THEN** the application and its `dotnet run` parent are no longer running when the build starts

#### Scenario: Unrelated process

- **GIVEN** a .NET process whose location is outside the project
- **WHEN** the plan is executed
- **THEN** that process keeps running

#### Scenario: Process cannot be stopped

- **GIVEN** a matched process that cannot be stopped
- **WHEN** the plan is executed
- **THEN** the user is told which process, with its PID, could not be stopped
- **AND** the remaining steps continue for the other services

#### Scenario: Nothing running

- **GIVEN** no process of the project is running
- **WHEN** the plan is executed
- **THEN** no stop step is performed or reported

### Requirement: Services are built before launch

A service that needs a build, as decided by the plan, SHALL be built before it is launched. The build SHALL run without the instrumentation environment. A build that leaves no library SHALL count as failed. A failed build SHALL be reported with the service name and the build output and SHALL NOT stop the other services from being built or launched. A service whose build failed SHALL NOT be launched.

#### Scenario: Build succeeds

- **GIVEN** a service without a built library
- **WHEN** the plan is executed
- **THEN** the service is built without the instrumentation variables set
- **AND** it is launched from the library the build produced

#### Scenario: Custom output directory

- **GIVEN** a repository that uses artifacts output (`artifacts/bin/<project>/debug/`)
- **WHEN** a service is built and launched
- **THEN** it is launched from the library in the artifacts directory

#### Scenario: Build leaves no library

- **GIVEN** a build that succeeds but produces no library for the service
- **WHEN** the plan is executed
- **THEN** the service is reported as a failed build and is not launched

#### Scenario: Existing build

- **GIVEN** a service whose built library is current
- **WHEN** the plan is executed
- **THEN** no build runs for it
- **AND** it is launched from the existing library

#### Scenario: One build fails

- **GIVEN** two services that need a build and the build of the first fails
- **WHEN** the plan is executed
- **THEN** the failure is reported with the first service's name and the build output
- **AND** the second service is built and launched
- **AND** the first service is not launched

#### Scenario: Interrupted during the build

- **GIVEN** the user presses Ctrl+C while a build runs
- **WHEN** the interruption is handled
- **THEN** the build stops promptly
- **AND** no service is launched
- **AND** the processes stopped before the build stay stopped and the user is told so

### Requirement: Every supported service is launched

The system SHALL launch every service of the project that the plan marks as instrumented, whether or not it was running before, and SHALL NOT launch services marked as not supported. Each service SHALL be started as `dotnet <library>` from the library the plan names, with the service's own project directory as its working directory.

#### Scenario: Services that were not running

- **GIVEN** a project with five supported services of which two were running
- **WHEN** the plan is executed
- **THEN** all five services are launched

#### Scenario: Unsupported service

- **GIVEN** a project with a supported service and a service targeting .NET Framework
- **WHEN** the plan is executed
- **THEN** only the supported service is launched
- **AND** the other service is reported as not instrumented automatically, with its reason

#### Scenario: Working directory

- **GIVEN** a service in a subdirectory of a solution
- **WHEN** it is launched
- **THEN** its working directory is that service's project directory, not the solution directory

### Requirement: Environment of a launched service

A launched service SHALL receive the activation and exporter environment shown in the preview, its own service name, and the environment dtwiz was started with. The environment SHALL be passed to the process only.

#### Scenario: Service environment

- **GIVEN** a service named `Order` and a local collector on port 4318
- **WHEN** it is launched
- **THEN** it receives the startup hook, profiler and auto-home variables of the installed instrumentation
- **AND** its OTLP endpoint is the local collector with HTTP protocol and delta metrics temporality
- **AND** its service name is `Order`

#### Scenario: Distinct service names

- **GIVEN** a project with services `Order` and `Delivery`
- **WHEN** they are launched
- **THEN** each receives its own service name

#### Scenario: Nothing written to disk

- **GIVEN** a launched service
- **WHEN** the project and the dtwiz directories are inspected
- **THEN** no generated file holds the launch environment

### Requirement: Each service listens on its own address

Unless the user's environment already sets one, a launched service SHALL be given the HTTP address of its `launchSettings.json` profile, or a free port when it has none or the port is taken. A change from the profile's port SHALL be reported. HTTPS addresses SHALL NOT be used.

#### Scenario: Launch profile address

- **GIVEN** a service whose launch profile lists `http://localhost:5221`
- **WHEN** it is launched and the port is free
- **THEN** it listens on that address

#### Scenario: Two services want the same port

- **GIVEN** two services whose launch profiles list the same port
- **WHEN** they are launched
- **THEN** the first gets the port and the second a free one, and the change is reported

#### Scenario: No launch profile

- **GIVEN** a service without `launchSettings.json`
- **WHEN** it is launched
- **THEN** it gets a free port

#### Scenario: Address set by the user

- **GIVEN** `ASPNETCORE_URLS` is set in the environment dtwiz runs in
- **WHEN** a service is launched
- **THEN** its address is left as set

### Requirement: Credentials and previous environment are not passed on

Dynatrace credentials SHALL be removed from the inherited environment and SHALL NOT be added, because the local collector holds them. The environment of the process that was stopped and the launch profiles of the project SHALL NOT be reproduced.

#### Scenario: Credentials not passed on

- **GIVEN** dtwiz runs with a Dynatrace platform token in its own environment
- **WHEN** a service is launched
- **THEN** no Dynatrace token is present in the service's environment

#### Scenario: Previous environment not restored

- **GIVEN** a service that was started with `PORT=5001` in its own environment
- **WHEN** it is relaunched by the plan
- **THEN** it does not receive `PORT=5001` from dtwiz

### Requirement: Preview states how services are started

When the plan stops running processes, the preview SHALL say once that services are started with dtwiz's environment and without the project's launch profiles (apart from the listen address), so settings the previous process had are not carried over. The preview SHALL list a launch step for every supported service and SHALL no longer say that stopping, building and launching are not performed.

#### Scenario: Services were running

- **GIVEN** a project with running processes
- **WHEN** the plan preview is shown
- **THEN** a single line says that services start with the current environment and without launch profiles
- **AND** each supported service has one launch step

#### Scenario: Nothing running

- **GIVEN** no process of the project is running
- **WHEN** the plan preview is shown
- **THEN** that line is not shown

#### Scenario: Not-yet-performed line removed

- **GIVEN** launching is available
- **WHEN** the plan preview is shown
- **THEN** it does not say that stopping, building and launching are not performed yet

### Requirement: Output of each service goes to a log file

The output of each launched service SHALL be written to its own log file in a dtwiz-owned directory in the user's home directory, outside the project and outside the instrumentation installation, so that an update of the instrumentation never removes the logs. A new launch of the same service SHALL replace its previous log. The summary SHALL name the log file of a failed service.

#### Scenario: Log location

- **GIVEN** a launched service named `Order`
- **WHEN** the service writes output
- **THEN** the output is in a file named after the service in the dtwiz-owned log directory
- **AND** no log file is created inside the project

#### Scenario: Instrumentation updated

- **GIVEN** logs exist from an earlier run
- **WHEN** the instrumentation installation is replaced by a newer release
- **THEN** the logs are still there

### Requirement: The instrumentation writes its own logs to a writable directory

The environment of a launched service SHALL direct the instrumentation's own logs to a directory the user can write, inside the dtwiz-owned log directory and outside the installation directory, unless the user already set that location in their environment. The preview SHALL show it with the other variables. A service SHALL NOT fail to start because the upstream default log directory is not writable.

#### Scenario: Default location is not writable

- **GIVEN** the upstream default log directory cannot be created by the current user
- **WHEN** a service is launched
- **THEN** the instrumentation logs to the directory named in the service's environment
- **AND** the service starts

#### Scenario: User chose a location

- **GIVEN** the user's environment already sets the instrumentation's log directory
- **WHEN** a service is launched
- **THEN** the user's value is kept

#### Scenario: Shown in the preview

- **GIVEN** the user did not set the log directory
- **WHEN** the plan preview is shown
- **THEN** the environment block lists the log directory variable with the dtwiz-owned path

### Requirement: Start-up result

After launching, the system SHALL wait a short settling time and report each started service with its name and process ID. A service that exits during that time SHALL be reported as failed with a pointer to its log, without affecting the other services. When no service started, the command SHALL end with a non-success status and tell the user to check the logs. When at least one service started, the command SHALL succeed and continue with the ingest watch.

#### Scenario: All services start

- **GIVEN** three supported services that run correctly
- **WHEN** the settling time has passed
- **THEN** each is listed with its name and PID
- **AND** the command goes on to wait for the first telemetry

#### Scenario: One service exits at start-up

- **GIVEN** a launched service that exits immediately, for example because its port is taken
- **WHEN** the settling time has passed
- **THEN** it is reported as failed with a pointer to its log
- **AND** the other services are listed as started
- **AND** the command succeeds

#### Scenario: No service started

- **GIVEN** every launched service exits during start-up
- **WHEN** the settling time has passed
- **THEN** the user is told that no service is running and to check the logs
- **AND** the command ends with a non-success status

#### Scenario: Service cannot be started at all

- **GIVEN** the `dotnet` command cannot be started for a service
- **WHEN** the plan is executed
- **THEN** that service is reported as failed with the reason
- **AND** the other services are still launched

### Requirement: Outcome after launch

When at least one service was launched, the outcome SHALL NOT say that automatic launch is not available. Manual steps (see `dotnet-instrumentation-plan` "Manual steps content") SHALL be shown once in the run output, only for services not instrumented automatically. After the services started, the command SHALL tell the user to send requests to them and SHALL finish with the ingest watch.

#### Scenario: Everything instrumented

- **GIVEN** every service of the project was launched
- **WHEN** the command ends
- **THEN** no manual-steps outcome and no walkthrough link are shown
- **AND** the ingest watch runs

#### Scenario: Some services not supported

- **GIVEN** one service was launched and another was skipped as not supported
- **WHEN** the command ends
- **THEN** the skipped service is named with its reason
- **AND** the walkthrough link is shown once in the run output, for that service
- **AND** the ingest watch runs and its footer shows `→ https://dt-url.net/otel-dotnet`

#### Scenario: Dry run

- **GIVEN** `--dry-run` is set
- **WHEN** the plan preview has been shown
- **THEN** nothing is stopped, built or launched and no log file is created

#### Scenario: Declined confirmation

- **GIVEN** the preview is shown
- **WHEN** the user declines
- **THEN** nothing is installed, stopped, built or launched
- **AND** the command exits without an error

### Requirement: Same behavior on Linux, macOS and Windows

Stopping, building, launching, interruption handling and logging SHALL behave the same on Linux, macOS and Windows. On Windows, a process SHALL be stopped before the build so that its executable and libraries are not locked, and the matching of processes SHALL work from the command line and executable path because no working directory is available.

#### Scenario: Windows application host in use

- **GIVEN** the platform is Windows and the application-host executable of a service is running
- **WHEN** the plan is executed
- **THEN** the process is stopped before the build so that the build can replace the executable

#### Scenario: Windows without a working directory

- **GIVEN** the platform is Windows
- **WHEN** processes of the project are matched
- **THEN** the match uses the command line and executable path of the process

#### Scenario: Paths with spaces

- **GIVEN** a project path that contains spaces
- **WHEN** a service is built and launched
- **THEN** both succeed

### Requirement: Launched services are recorded

After a service has started, the system SHALL record it (service name, project directory, the library it runs, and the process ID and start time of the started process) in a dtwiz-owned file in the user's home directory, so that `dtwiz uninstall otel` can identify the services dtwiz launched. A failure to write the record SHALL NOT fail the launch. A service that failed to start SHALL NOT be recorded. Starting the same service again SHALL replace its record instead of adding a second one.

#### Scenario: Service started

- **GIVEN** a service started successfully
- **WHEN** the launch has finished
- **THEN** the record contains that service

#### Scenario: Service failed to start

- **GIVEN** a service exited during start-up and was reported as failed
- **WHEN** the launch has finished
- **THEN** the record does not contain it

#### Scenario: Launched again

- **GIVEN** a service is already recorded
- **WHEN** dtwiz launches it again
- **THEN** the record holds one entry for that service

#### Scenario: Record cannot be written

- **GIVEN** the home directory is read-only
- **WHEN** services are launched
- **THEN** the services run and the launch succeeds
