# Spec Delta

## MODIFIED Requirements

### Requirement: Manual steps content

The manual steps SHALL be a numbered step of the install summary. The step SHALL say that the project, or the listed services, can't be instrumented automatically and why; then show the walkthrough link on the line `Guide: https://dt-url.net/otel-dotnet`; then the exporter environment for the local collector: the OTLP endpoint, the HTTP protobuf protocol and delta metrics temporality. They SHALL NOT include the `OTEL_*_EXPORTER` variables, which only the automatic instrumentation reads, activation variables, a service name or a Dynatrace token.

#### Scenario: Nothing can be instrumented

- **GIVEN** every service of the project is skipped, for example because it targets .NET 8
- **WHEN** the plan preview is shown and the plan is executed
- **THEN** the preview names each service with its reason and says the application is not instrumented automatically
- **AND** the summary step says the project can't be instrumented automatically and lists each service with its reason
- **AND** the walkthrough link and the exporter environment for the local collector follow

#### Scenario: Only some services are skipped

- **GIVEN** one service is launched and another is skipped
- **WHEN** the plan is executed
- **THEN** the summary step does not call the whole project non-instrumentable
- **AND** the step names the services that are skipped, followed by the manual steps

#### Scenario: No credential in the manual steps

- **GIVEN** manual steps are printed
- **WHEN** their content is inspected
- **THEN** it contains no token, no activation variable and no service name

### Requirement: Walkthrough link for manual steps

The manual-steps outcome SHALL show the Dynatrace .NET walkthrough as the plain URL on the line `Guide: https://dt-url.net/otel-dotnet`, below the reason of a manual plan or below the services that are not instrumented automatically, inside the summary step. It SHALL NOT be shown when every service was launched. The link SHALL be shown once in the run output. The post-install watch footer SHALL repeat it in its reminder, as specified in `otel-install-summary`.

#### Scenario: After services that are not instrumented automatically

- **GIVEN** the plan launched some services and skipped others as not supported
- **WHEN** execution ends
- **THEN** the summary step names the skipped services with their reasons
- **AND** `Guide: https://dt-url.net/otel-dotnet` follows

#### Scenario: Terminal without link support

- **GIVEN** the terminal cannot show links
- **WHEN** the summary is shown
- **THEN** the line reads `Guide: https://dt-url.net/otel-dotnet`, the same as on a terminal with link support

#### Scenario: After a manual plan

- **GIVEN** nothing can be instrumented automatically
- **WHEN** execution ends
- **THEN** the reason in the summary step is followed by the same link

#### Scenario: Not repeated

- **GIVEN** the walkthrough link was shown in the summary
- **WHEN** the run output before the summary and the summary itself are inspected
- **THEN** `https://dt-url.net/otel-dotnet` appears exactly once

#### Scenario: Watch footer reminder

- **GIVEN** the summary listed the .NET manual step as its only step
- **WHEN** the post-install watch screen is drawn
- **THEN** the footer shows `→ https://dt-url.net/otel-dotnet` below the reminder line
