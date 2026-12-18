# otel-manual-instrumentation-guidance Specification

## Purpose

Tells the user which languages dtwiz cannot instrument with OpenTelemetry automatically and points them to the Dynatrace instrumentation guide for each, so they can instrument the application by hand while dtwiz installs the OTel Collector.

## Requirements

### Requirement: Unsupported languages are a fixed set with stable guide links

dtwiz SHALL treat exactly C++, Elixir, Erlang, PHP, Ruby and Rust as languages it cannot instrument automatically. Each SHALL have a fixed selection key and a guide link of the form `https://dt-url.net/otel-<slug>`. A separate "Other language" entry SHALL link to `https://dt-url.net/otel-walkthroughs`. Links SHALL be `dt-url.net` short links, never direct `docs.dynatrace.com` URLs.

#### Scenario: Keys and links of the unsupported languages

- **GIVEN** any dtwiz build that contains this change
- **WHEN** the unsupported-language entries are listed
- **THEN** they are, in this order: `[p]` PHP `https://dt-url.net/otel-php`, `[c]` C++ `https://dt-url.net/otel-cpp`, `[r]` Ruby `https://dt-url.net/otel-ruby`, `[u]` Rust `https://dt-url.net/otel-rust`, `[e]` Elixir `https://dt-url.net/otel-elixir`, `[l]` Erlang `https://dt-url.net/otel-erlang`, `[o]` Other language `https://dt-url.net/otel-walkthroughs`

#### Scenario: Auto-instrumented languages are not offered

- **GIVEN** any dtwiz build that contains this change
- **WHEN** the unsupported-language entries are listed
- **THEN** no entry names Python, Java, Node.js, Go or .NET

### Requirement: Project prompt lists unsupported languages with their links

The interactive project prompt of `dtwiz setup` and `dtwiz install otel` (without `--project`) SHALL keep its numbered list for auto-instrumentable projects only. Below it, it SHALL list every unsupported language and the "Other language" entry with its key, name and guide link, under a heading that states that dtwiz cannot instrument these languages automatically and that a selection installs the OTel Collector for the user to instrument the app with the guide.

#### Scenario: Prompt shows the letter list with links

- **GIVEN** the scan finds one Python project at `~/shop`
- **WHEN** the user runs `dtwiz install otel`
- **THEN** the prompt lists `~/shop` as numbered entry `[1]`
- **AND** below it shows the heading that explains what dtwiz cannot do and what a selection does
- **AND** shows one entry per unsupported language and for Other language, each with its key, name and guide link

#### Scenario: Numbered list is unchanged

- **GIVEN** a scan root that contains `~/shop/requirements.txt` and `~/rust-app/Cargo.toml`
- **WHEN** the user runs `dtwiz setup` and selects the OpenTelemetry method
- **THEN** the numbered list contains only `~/shop`
- **AND** `~/rust-app` is not listed as a project

#### Scenario: Prompt with no detected projects

- **GIVEN** the scan finds no project
- **WHEN** the user runs `dtwiz install otel`
- **THEN** the prompt shows the unsupported-language entries with their links and the `[s]` skip entry, and no numbered entry

### Requirement: Selecting an unsupported language shows its guide immediately

When the user selects an unsupported language in the prompt, dtwiz SHALL state that it cannot instrument that language automatically and print its guide link before the install preview. It SHALL then show the OTel Collector preview without an auto-instrumentation section.

#### Scenario: User selects PHP

- **GIVEN** the project prompt of `dtwiz install otel` is shown
- **WHEN** the user enters `p`
- **THEN** dtwiz states that it cannot instrument PHP automatically and prints `https://dt-url.net/otel-php`
- **AND** then prints the OTel Collector preview with no auto-instrumentation section

#### Scenario: Guide is shown in a dry run

- **GIVEN** the user runs `dtwiz install otel --dry-run`
- **WHEN** the user enters `r` in the project prompt
- **THEN** dtwiz prints `https://dt-url.net/otel-ruby`
- **AND** ends with the dry-run notice and installs nothing

#### Scenario: Guide is shown when the user cancels

- **GIVEN** the project prompt of `dtwiz install otel` is shown
- **WHEN** the user enters `u` and then declines the installation
- **THEN** `https://dt-url.net/otel-rust` was already printed before the confirmation prompt
- **AND** nothing is installed and the command exits with code 0

#### Scenario: User selects Other language

- **GIVEN** the project prompt of `dtwiz install otel` is shown
- **WHEN** the user enters `o`
- **THEN** dtwiz prints `https://dt-url.net/otel-walkthroughs` as the guide for other languages
- **AND** then prints the OTel Collector preview

#### Scenario: Skip is unchanged

- **GIVEN** the project prompt of `dtwiz install otel` is shown
- **WHEN** the user enters `s`
- **THEN** no guide link is printed
- **AND** the OTel Collector preview is shown without instrumentation

### Requirement: Watch footer repeats the selected guide

After a confirmed install in which the user selected an unsupported language, either in the prompt or through `--project`, the post-install watch footer SHALL ask the user to instrument their app in that language and show the same guide link. For "Other language" it SHALL point to the walkthroughs with `https://dt-url.net/otel-walkthroughs`.

#### Scenario: Footer after selecting Ruby

- **GIVEN** the user selected `r` and confirmed the install
- **WHEN** the post-install watch screen is drawn
- **THEN** its footer names Ruby and shows `https://dt-url.net/otel-ruby`

#### Scenario: Footer after selecting Other language

- **GIVEN** the user selected `o` and confirmed the install
- **WHEN** the post-install watch screen is drawn
- **THEN** its footer shows `https://dt-url.net/otel-walkthroughs`

#### Scenario: Footer without a selected language is unchanged

- **GIVEN** the user selected `[1]`, an auto-instrumentable Python project, and confirmed the install
- **WHEN** the post-install watch screen is drawn
- **THEN** its footer shows no instrumentation guide link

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
