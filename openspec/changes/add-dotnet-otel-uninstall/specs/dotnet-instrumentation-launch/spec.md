# Spec Delta

## ADDED Requirements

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
