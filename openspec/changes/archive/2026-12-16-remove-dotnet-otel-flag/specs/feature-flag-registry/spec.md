# Spec Delta

## REMOVED Requirements

### Requirement: `DotNetOtel` flag gates .NET OpenTelemetry support

**Reason**: .NET OpenTelemetry instrumentation is generally available, so the flag has nothing left to gate.
**Migration**: None needed. `--dotnet-otel` is rejected as an unknown flag and `DTWIZ_DOTNET_OTEL` is ignored. Behavior is described in `dotnet-otel-instrumentation` "`.NET` instrumentation is generally available".
