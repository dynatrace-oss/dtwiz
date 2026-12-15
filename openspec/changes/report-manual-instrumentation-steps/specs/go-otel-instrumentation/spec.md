# Spec Delta

## MODIFIED Requirements

### Requirement: Per-service fallback to client-only instrumentation

If compile-time instrumentation cannot be used for a service (tool installation fails, or the instrumented build fails), the system SHALL fall back to client-only instrumentation for that service only, tell the user what happened, and continue with the remaining services. Client-only instrumentation emits traces, metrics and logs to the configured endpoint and traces outgoing HTTP calls; incoming requests are not traced automatically.

#### Scenario: Tool installation fails

- **GIVEN** compile-time instrumentation is planned
- **WHEN** installing the tool fails
- **THEN** all services fall back to client-only instrumentation
- **AND** the user is told that only outgoing calls will be traced

#### Scenario: One service fails to build with the tool

- **GIVEN** two services, one of which cannot be built by the instrumentation tool
- **WHEN** the services are built
- **THEN** the failing service is rebuilt with client-only instrumentation
- **AND** the other service keeps compile-time instrumentation

#### Scenario: Fallback is visible in the final summary

- **GIVEN** the service `worker` used the fallback and was launched with PID 4712
- **WHEN** the install summary is printed
- **THEN** it lists `worker` with the label `partial` and the result `launched (PID 4712), traces outgoing HTTP calls only`
- **AND** the indented line `Guide: https://dt-url.net/otel-go` follows
- **AND** `worker` is not listed as a step under `What you still need to do`

### Requirement: Manual steps content

Manual steps SHALL be a numbered step of the install summary, printed after the collector is installed. The step SHALL name the project and, when only some services are affected, each of those services with its reason. It SHALL list the environment variables to set (pointing at the local collector, with no Dynatrace token), and the line `Guide: https://dt-url.net/otel-go`. The manual steps SHALL NOT be printed a second time in the run output.

#### Scenario: Manual steps point at the local collector

- **GIVEN** a manual outcome and a local collector on port 4318
- **WHEN** the manual steps are printed
- **THEN** the endpoint shown is `http://127.0.0.1:4318`
- **AND** no Dynatrace token or authorization header is shown
- **AND** the walkthrough link is included

#### Scenario: Manual steps appear once, in the summary

- **GIVEN** the service `reports` of `./shop` failed to build with both methods and the service `api` was launched
- **WHEN** the user runs `dtwiz install otel --project ./shop --yes`
- **THEN** the build output names the failure of `reports`
- **AND** the install summary lists the step `./shop: instrument these services by hand` with `reports: build failed` and `Guide: https://dt-url.net/otel-go` below it
- **AND** the build and launch output before the summary does not contain `https://dt-url.net/otel-go`
