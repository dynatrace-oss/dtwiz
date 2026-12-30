# Spec Delta

## MODIFIED Requirements

### Requirement: Errors are classified using the structured taxonomy

The system SHALL classify every error into exactly one taxonomy category and report that category,
together with any attributes defined for it, on the terminal event. The categories and their
attributes are defined in `design.md`.

#### Scenario: Missing environment variable

- **GIVEN** `DT_ENVIRONMENT` is not set and the user runs a command that requires credentials
- **WHEN** credential validation fails
- **THEN** the terminal event reports the config-error category
- **AND** the missing field is named in the event

#### Scenario: Multiple missing fields captured in a single event

- **GIVEN** both `DT_ENVIRONMENT` and `DT_PLATFORM_TOKEN` are not set
- **WHEN** credential validation fails
- **THEN** one terminal event reports the config-error category
- **AND** both missing fields are named in that single event

#### Scenario: Missing dependency

- **GIVEN** a required external binary such as `helm` is not installed
- **WHEN** the binary is not found on the system
- **THEN** the terminal event reports the dependency-missing category
- **AND** the name of the missing binary is included

#### Scenario: Platform not supported

- **GIVEN** the user runs an install method on an operating system it does not support
- **WHEN** the installer checks the platform
- **THEN** the terminal event reports the platform-unsupported category
- **AND** no additional attributes are included

#### Scenario: Unrecognised error

- **GIVEN** a command fails with an error matching no specific category
- **WHEN** the error is classified
- **THEN** the terminal event reports the `unknown_error` category
- **AND** `unknown.reason` is `unmatched` and `unknown.error_type` names the type of the error
- **AND** the event does not report the `install_failed` category

#### Scenario: Failed install step

- **GIVEN** an install step fails and the error identifies the step
- **WHEN** the error is classified
- **THEN** the terminal event reports the `install_failed` category
- **AND** the failing step is included as `install.step`

## ADDED Requirements

### Requirement: Failed events carry the sanitised error message

The system SHALL include the failure message as `error.message` in the body of every `failed` event,
after redacting credentials and shortening the user's home directory to `~`. The message SHALL NOT be
truncated, and SHALL NOT be part of the `User-Agent`.

#### Scenario: Unrecognised error carries its message

- **GIVEN** `dtwiz install kubernetes` fails with the error `helm: Kubernetes cluster unreachable`
- **WHEN** the failed event is sent
- **THEN** the event body reports `error.message` as `helm: Kubernetes cluster unreachable`
- **AND** the event reports its error category as usual

#### Scenario: Message of a classified error

- **GIVEN** a download fails with a network error and the message `download failed: network error: timeout`
- **WHEN** the failed event is sent
- **THEN** the event reports the network-error category and its attributes
- **AND** `error.message` is `download failed: network error: timeout`

#### Scenario: Dynatrace token is redacted

- **GIVEN** a failure whose message contains `Api-Token dt0c01.ABCDEF12.0123456789ABCDEF0123456789ABCDEF`
- **WHEN** the failed event is sent
- **THEN** `error.message` contains `Api-Token [redacted]`
- **AND** no part of the token value appears anywhere in the event

#### Scenario: Secret-looking values are redacted

- **GIVEN** a failure whose message contains `token=s3cr3tvalue` or `"password": "hunter2"`
- **WHEN** the failed event is sent
- **THEN** each value is replaced by `[redacted]` in `error.message`
- **AND** the key names stay readable

#### Scenario: Home directory is shortened

- **GIVEN** the home directory is `/home/alice` and a failure reports `open /home/alice/project/go.mod: permission denied`
- **WHEN** the failed event is sent
- **THEN** `error.message` is `open ~/project/go.mod: permission denied`

#### Scenario: Long message is sent whole

- **GIVEN** a failure whose message is 5000 characters long and contains no credentials
- **WHEN** the failed event is sent
- **THEN** `error.message` holds all 5000 characters

#### Scenario: User cancellation carries no message

- **GIVEN** the user declines the confirmation prompt
- **WHEN** the cancelled event is sent
- **THEN** the event reports the user-cancelled category
- **AND** the event carries no `error.message`

#### Scenario: Successful run carries no message

- **GIVEN** a command succeeds
- **WHEN** the completed event is sent
- **THEN** the event carries no `error.message`
