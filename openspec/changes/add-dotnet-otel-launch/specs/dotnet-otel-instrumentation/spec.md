# Spec Delta

## ADDED Requirements

### Requirement: Delivery in steps

.NET instrumentation SHALL be delivered in steps: (1) detection, (2) plan preview, (3) installation, (4) launch, (5) uninstall and ingest watch. Steps 1 to 4 have shipped; step 5 has not, so dtwiz does not yet stop or remove the services it launched. A service that cannot be instrumented automatically SHALL end in the manual-steps outcome.

#### Scenario: Service that cannot be instrumented

- **GIVEN** the flag is enabled and a selected project has a service targeting `net8.0`
- **WHEN** the plan is executed
- **THEN** that service is not built or launched
- **AND** the user is pointed to the Dynatrace .NET walkthrough for it

## MODIFIED Requirements

### Requirement: Supported application targets

The system SHALL instrument framework-dependent applications on a modern .NET version the upstream instrumentation supports (.NET 10 or newer for the current release). Self-contained and native-AOT applications SHALL be reported as not supported by this method. .NET Framework applications, IIS-hosted applications and Windows services SHALL be reported as not supported initially.

#### Scenario: Runtime version below the supported minimum

- **GIVEN** a service targeting `net8.0`
- **WHEN** the plan is built
- **THEN** the service is marked as not supported with the reason that the instrumentation needs .NET 10 or newer

#### Scenario: Self-contained application

- **GIVEN** a service published as self-contained
- **WHEN** the plan is built
- **THEN** the service is marked as not supported with the reason
- **AND** the manual-steps outcome is offered for it

#### Scenario: .NET Framework application

- **GIVEN** a service targeting .NET Framework
- **WHEN** the plan is built
- **THEN** the service is marked as not supported yet with the reason

## REMOVED Requirements

### Requirement: Delivery in steps behind the flag

**Reason**: Replaced by `Delivery in steps`, whose scenarios describe the behavior after launching ships.
**Migration**: See `Delivery in steps` in the ADDED requirements of this change.
