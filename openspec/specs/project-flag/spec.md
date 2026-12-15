# Spec: project flag

## Purpose

Define the `--project` flag on `install otel` and `install otel-python` for specifying a project directory directly.

## Requirements

### Requirement: --project flag on install otel and install otel-python

`install otel` and `install otel-python` SHALL accept a `--project <path>` flag that skips interactive project scanning and selection, using the given path directly.

#### Scenario: --project provided to install otel

- **WHEN** `--project <path>` is passed to `install otel`
- **THEN** `InstallOtelCollector` SHALL skip `detectAllProjects` and `selectProject`
- **AND** SHALL detect the runtime from the files at `<path>`
- **AND** SHALL build the instrumentation plan directly from that path

#### Scenario: --project provided to install otel-python

- **WHEN** `--project <path>` is passed to `install otel-python`
- **THEN** `InstallOtelPython` SHALL use the provided path directly without scanning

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

### Requirement: --project flag on install otel-go and install otel-dotnet

`install otel-go` and `install otel-dotnet` SHALL accept a `--project <path>` flag that skips interactive project scanning and selection and uses the given path directly. The flag SHALL behave as it does on `install otel-python`.

#### Scenario: --project provided to install otel-go

- **GIVEN** `./orders-api` is a Go project
- **WHEN** `--project ./orders-api` is passed to `install otel-go`
- **THEN** no project scan or selection prompt is shown
- **AND** the instrumentation plan is built from `./orders-api`

#### Scenario: --project provided to install otel-dotnet

- **GIVEN** `./billing-web` is a .NET project
- **WHEN** `--project ./billing-web` is passed to `install otel-dotnet`
- **THEN** no project scan or selection prompt is shown
- **AND** the instrumentation plan is built from `./billing-web`

#### Scenario: --project path does not exist

- **GIVEN** `./missing` does not exist
- **WHEN** `--project ./missing` is passed to `install otel-go` or `install otel-dotnet`
- **THEN** the command fails with `project path not found: ./missing`

#### Scenario: --project and --yes together

- **GIVEN** `<path>` is a valid Go or .NET project respectively
- **WHEN** both `--project <path>` and `--yes` are passed to `install otel-go` or `install otel-dotnet`
- **THEN** the project is pre-selected and no confirmation prompt is shown
- **AND** installation proceeds fully non-interactively

#### Scenario: Flag on existing commands unchanged

- **WHEN** `--project <path>` is passed to `install otel`, `install otel-python`, `install otel-node` or `install otel-java`
- **THEN** behavior is the same as before this change
