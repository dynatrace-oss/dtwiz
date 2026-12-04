# Spec Delta

## MODIFIED Requirements

### Requirement: Supported application targets

The system SHALL instrument framework-dependent applications on a modern .NET version the upstream instrumentation supports (.NET 10 or newer for the current release). Self-contained and native-AOT applications SHALL be reported as not supported by this method. .NET Framework applications, IIS-hosted applications and Windows services SHALL be reported as not supported initially. A service that cannot be instrumented automatically SHALL NOT be built or launched and SHALL end in the manual-steps outcome.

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

#### Scenario: Service that cannot be instrumented

- **GIVEN** the flag is enabled and a selected project has a service targeting `net8.0`
- **WHEN** the plan is executed
- **THEN** that service is not built or launched
- **AND** the user is pointed to the Dynatrace .NET walkthrough for it

## REMOVED Requirements

### Requirement: Delivery in steps

**Reason**: It described how the feature was rolled out (detection, plan, install, launch, uninstall), not behavior the system must have. All steps have shipped, so the requirement is obsolete. The manual-steps behavior it carried moved into "Supported application targets"; removal is specified by `dotnet-otel-uninstall`.

**Migration**: None. No behavior changes.
