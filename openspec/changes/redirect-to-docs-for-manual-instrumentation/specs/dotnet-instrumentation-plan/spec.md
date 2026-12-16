# Spec Delta

## MODIFIED Requirements

### Requirement: Walkthrough link for manual steps

The manual-steps outcome SHALL show "Instrument your .NET app" as a link to the Dynatrace .NET walkthrough, introduced by "For manual instrumentation follow:", after the reason of a manual plan and after the services that are not instrumented automatically. It SHALL NOT be shown when every service was launched. Where the terminal cannot show links, the address SHALL be shown below the text. The link SHALL be shown once in the run output, and the post-install watch footer SHALL repeat the walkthrough address.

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

- **GIVEN** `Billing.Api` of `./billing-web` was launched and `Billing.Legacy` was skipped because it targets `net8.0`
- **WHEN** the user runs `dtwiz install otel-dotnet --project ./billing-web --yes`
- **THEN** the run output before the post-install watch contains "For manual instrumentation follow:" exactly once
- **AND** the post-install watch footer shows `→ https://dt-url.net/otel-dotnet`
