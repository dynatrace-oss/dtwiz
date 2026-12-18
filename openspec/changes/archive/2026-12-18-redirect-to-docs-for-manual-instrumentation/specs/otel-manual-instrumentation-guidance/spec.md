# Spec Delta

## ADDED Requirements

### Requirement: Watch footer repeats the runtime guide when a run leaves manual work

After a confirmed run of `dtwiz setup`, `dtwiz install otel` or a standalone `dtwiz install otel-<language>` command that leaves part of a Go, .NET, Python, Java or Node.js project to the user, the post-install watch footer SHALL show, above the QuickStart line, one fixed call to action for the runtime and its guide link. Service names and reasons SHALL stay in the run output and SHALL NOT appear in the footer.

#### Scenario: Go service with client-only instrumentation

- **GIVEN** `./shop` is a Go project with the services `api` and `worker`
- **AND** the instrumented build of `worker` fails, so `worker` is built with client-only instrumentation, and both services are launched
- **WHEN** the user runs `dtwiz install otel --project ./shop --yes` and the post-install watch screen is drawn
- **THEN** its footer shows `👉 Finish instrumenting your Go app` and on the next line `→ https://dt-url.net/otel-go`
- **AND** the QuickStart line follows these two lines
- **AND** the footer does not name `api` or `worker`

#### Scenario: Go service left to manual steps

- **GIVEN** in `./shop` the service `api` is launched and the service `reports` fails to build with every method
- **WHEN** the user runs `dtwiz install otel-go --project ./shop --yes` and the post-install watch screen is drawn
- **THEN** its footer shows `👉 Finish instrumenting your Go app` and `→ https://dt-url.net/otel-go`

#### Scenario: Whole Go project left to manual steps

- **GIVEN** `./shop` is a Go project and no Go toolchain is found on the PATH
- **WHEN** the user runs `dtwiz install otel --project ./shop --yes` and the collector starts
- **THEN** the post-install watch footer shows `👉 Finish instrumenting your Go app` and `→ https://dt-url.net/otel-go`
- **AND** the command exits with exit code 0 when the watch ends

#### Scenario: .NET service not instrumented automatically

- **GIVEN** `./billing-web` is a .NET project in which `Billing.Api` targets `net10.0` and `Billing.Legacy` targets `net8.0`
- **WHEN** the user runs `dtwiz install otel-dotnet --project ./billing-web --yes`, `Billing.Api` is launched and `Billing.Legacy` is skipped
- **THEN** the post-install watch footer shows `👉 Finish instrumenting your .NET app` and `→ https://dt-url.net/otel-dotnet`

#### Scenario: Whole .NET project left to manual steps in setup

- **GIVEN** the scan finds `~/billing-web`, a .NET project whose only service targets `net8.0`
- **WHEN** the user runs `dtwiz setup`, selects the OpenTelemetry method, selects `~/billing-web` and confirms
- **THEN** the collector is installed and the post-install watch footer shows `👉 Finish instrumenting your .NET app` and `→ https://dt-url.net/otel-dotnet`

#### Scenario: Fully instrumented Go project

- **GIVEN** every service of `./shop` is built with compile-time instrumentation and launched
- **WHEN** the user runs `dtwiz install otel --project ./shop --yes` and the post-install watch screen is drawn
- **THEN** its footer shows the QuickStart line and no instrumentation guide link

#### Scenario: Fully instrumented .NET project

- **GIVEN** every service of `./billing-web` is launched with the instrumentation
- **WHEN** the user runs `dtwiz install otel-dotnet --project ./billing-web --yes` and the post-install watch screen is drawn
- **THEN** its footer shows the QuickStart line and no instrumentation guide link

#### Scenario: Every Go build fails

- **GIVEN** every service of `./shop` fails to build with every method
- **WHEN** the user runs `dtwiz install otel --project ./shop --yes`
- **THEN** the run output shows the manual steps with `https://dt-url.net/otel-go`
- **AND** the command exits with exit code 1 and no post-install watch starts

#### Scenario: Python services without framework instrumentations

- **GIVEN** `./reports` is a Python project with the entrypoint `app.py`
- **AND** dtwiz cannot detect the framework instrumentation packages that the project needs
- **WHEN** the user runs `dtwiz install otel-python --project ./reports --yes`, the application is launched and the post-install watch screen is drawn
- **THEN** its footer shows `👉 Finish instrumenting your Python app` and `→ https://docs.dynatrace.com/latest/ingest/opentelemetry/walkthroughs/python-auto`

#### Scenario: Python project without an entrypoint

- **GIVEN** `./reports` has a `requirements.txt` and none of the entrypoint files that dtwiz looks for
- **WHEN** the user runs `dtwiz install otel --project ./reports --yes` and the collector starts
- **THEN** the post-install watch footer shows `👉 Finish instrumenting your Python app` and `→ https://docs.dynatrace.com/latest/ingest/opentelemetry/walkthroughs/python-auto`

#### Scenario: Node.js project without an entrypoint

- **GIVEN** `./storefront` has a `package.json` whose `start` script runs `node dist/main.js`, `dist/main.js` does not exist, and the project is not a Next.js or Nuxt project
- **WHEN** the user runs `dtwiz install otel --project ./storefront --yes`
- **THEN** before the preview the run output says `No Node.js entrypoint found in ./storefront.`, lists what dtwiz looked for, and says `Build the project or add one of these, then run dtwiz again.`
- **AND** after the collector starts, the post-install watch footer shows `👉 Finish instrumenting your Node.js app` and `→ https://docs.dynatrace.com/latest/ingest/opentelemetry/walkthroughs/nodejs`

#### Scenario: Java submodule without an entrypoint

- **GIVEN** `./orders` is a Maven multi-module project with the submodules `api` and `batch`, and only `api` has a runnable entrypoint after the build
- **WHEN** the user runs `dtwiz install otel-java --project ./orders --yes`, `api` is launched and `batch` is skipped
- **THEN** the post-install watch footer shows `👉 Finish instrumenting your Java app` and `→ https://docs.dynatrace.com/latest/ingest/opentelemetry/walkthroughs/java-auto`

#### Scenario: Fully instrumented Python project

- **GIVEN** `./reports` is a Python project with the entrypoint `app.py`, and dtwiz installs every framework instrumentation package it needs
- **WHEN** the user runs `dtwiz install otel-python --project ./reports --yes`, the application is launched and the post-install watch screen is drawn
- **THEN** its footer shows the QuickStart line and no instrumentation guide link

#### Scenario: Run that ends with an error

- **GIVEN** `./orders` is a single-module Java project without a runnable entrypoint and without Maven or Gradle
- **WHEN** the user runs `dtwiz install otel-java --project ./orders --yes`
- **THEN** the command exits with exit code 1 and no post-install watch starts
