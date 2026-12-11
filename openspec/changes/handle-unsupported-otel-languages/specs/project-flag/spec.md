# Spec Delta

## MODIFIED Requirements

### Requirement: --project flag on install otel and install otel-python

`install otel` and `install otel-python` SHALL accept a `--project <path>` flag that skips interactive project scanning and selection, using the given path directly.

#### Scenario: --project provided to install otel

- **GIVEN** `<path>` contains the project markers of a runtime that dtwiz instruments automatically
- **WHEN** `--project <path>` is passed to `install otel`
- **THEN** dtwiz SHALL NOT scan for projects and SHALL NOT show the project prompt
- **AND** SHALL detect the runtime from the marker files at `<path>`
- **AND** SHALL show the auto-instrumentation plan for the project at `<path>` in the install preview

#### Scenario: --project provided to install otel-python

- **WHEN** `--project <path>` is passed to `install otel-python`
- **THEN** the installer SHALL use the provided path directly and SHALL NOT scan for projects

#### Scenario: --project path does not exist

- **WHEN** `--project <path>` is passed and `<path>` does not exist on disk
- **THEN** the installer SHALL exit with a clear error: `project path not found: <path>`

#### Scenario: --project not provided (default behavior unchanged)

- **WHEN** `--project` is not passed
- **THEN** the existing scan → list → select flow SHALL run unchanged

#### Scenario: --project and --yes together

- **WHEN** both `--project <path>` and `--yes` are passed
- **THEN** the project is pre-selected and no confirmation prompt is shown
- **AND** installation proceeds fully non-interactively

## ADDED Requirements

### Requirement: --project on an unsupported-language project offers the collector with a guide

When `install otel --project <path>` finds no marker of an auto-instrumented runtime but a marker of an unsupported language, dtwiz SHALL name the language, the directory and the marker, state that it cannot instrument the language automatically, and print its guide link. It SHALL then show the collector preview and install the collector without instrumentation on confirmation, exiting with code 0.

#### Scenario: Rust project with confirmation

- **GIVEN** `./rust-app` contains only `Cargo.toml` and `src/main.rs`
- **WHEN** the user runs `dtwiz install otel --project ./rust-app` and confirms the installation
- **THEN** dtwiz reports a Rust project in `./rust-app`, found by `Cargo.toml`
- **AND** states that it cannot instrument Rust automatically and prints `https://dt-url.net/otel-rust`
- **AND** shows the OTel Collector preview with no auto-instrumentation section
- **AND** installs the OTel Collector, and the watch footer shows `https://dt-url.net/otel-rust`
- **AND** exits with code 0

#### Scenario: Ruby project with --yes

- **GIVEN** `./shop` contains only `Gemfile` and `config.ru`
- **WHEN** the user runs `dtwiz install otel --project ./shop --yes`
- **THEN** dtwiz prints `https://dt-url.net/otel-ruby`
- **AND** installs the OTel Collector without a confirmation prompt
- **AND** exits with code 0

#### Scenario: Unsupported-language project in a dry run

- **GIVEN** `./api` contains only `composer.json`
- **WHEN** the user runs `dtwiz install otel --project ./api --dry-run`
- **THEN** dtwiz prints `https://dt-url.net/otel-php`
- **AND** shows the OTel Collector preview and the dry-run notice
- **AND** installs nothing and exits with code 0

#### Scenario: User declines the install

- **GIVEN** `./svc` contains only `mix.exs`
- **WHEN** the user runs `dtwiz install otel --project ./svc` and declines the installation
- **THEN** `https://dt-url.net/otel-elixir` was already printed before the confirmation prompt
- **AND** nothing is installed and the command exits with code 0

### Requirement: Unsupported languages are recognised by fixed marker files

For `install otel --project <path>`, dtwiz SHALL recognise an unsupported language only by these files directly in `<path>`: `composer.json` (PHP), `Gemfile` (Ruby), `Cargo.toml` (Rust), `mix.exs` (Elixir), `rebar.config` (Erlang). C++ SHALL have no marker.

#### Scenario: Each marker selects its language

- **GIVEN** a directory that contains exactly one of `composer.json`, `Gemfile`, `Cargo.toml`, `mix.exs` or `rebar.config`
- **WHEN** the user runs `dtwiz install otel --project <dir> --dry-run`
- **THEN** dtwiz reports PHP, Ruby, Rust, Elixir or Erlang respectively, with the matching guide link

#### Scenario: Marker in a subdirectory is ignored

- **GIVEN** `./mono` contains only the subdirectory `svc/` with `svc/Cargo.toml`
- **WHEN** the user runs `dtwiz install otel --project ./mono`
- **THEN** dtwiz does not report a Rust project and fails with `no project found in ./mono`

### Requirement: Auto-instrumented runtime markers take precedence over unsupported-language markers

When a `--project` directory holds markers of both an auto-instrumented runtime and an unsupported language, dtwiz SHALL treat it as the auto-instrumented runtime and SHALL NOT print a guide link.

#### Scenario: Rails app with package.json

- **GIVEN** `./rails-app` contains `Gemfile` and `package.json`
- **WHEN** the user runs `dtwiz install otel --project ./rails-app`
- **THEN** dtwiz builds the Node.js instrumentation plan
- **AND** no guide link is printed

### Requirement: --project on a directory without known markers fails with "no project found"

When `install otel --project <path>` points to an existing directory with no marker of an auto-instrumented runtime and no marker of an unsupported language, dtwiz SHALL stop before any preview with the error `no project found in <path>` and exit with code 1.

#### Scenario: C++ project directory

- **GIVEN** `./engine` contains only `CMakeLists.txt` and `main.cpp`
- **WHEN** the user runs `dtwiz install otel --project ./engine`
- **THEN** the command fails with `no project found in ./engine`
- **AND** no preview is printed and nothing is installed
- **AND** the command exits with code 1
