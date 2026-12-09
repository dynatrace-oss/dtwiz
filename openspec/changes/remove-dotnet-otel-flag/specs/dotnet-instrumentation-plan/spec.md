# Spec Delta

## REMOVED Requirements

### Requirement: Plan is offered for a selected .NET project

**Reason**: The requirement was conditional on the `DTWIZ_DOTNET_OTEL` flag, which is removed.
**Migration**: Replaced by "Plan is offered for every selected .NET project" below.

## ADDED Requirements

### Requirement: Plan is offered for every selected .NET project

Selecting a detected .NET project SHALL build an instrumentation plan for it and offer that plan through the same preview and confirmation flow as the other runtimes.

#### Scenario: Project selected

- **GIVEN** a detected .NET project with one runnable service
- **WHEN** the user selects the project
- **THEN** a plan preview for that project is shown instead of the step-1 manual-steps outcome
