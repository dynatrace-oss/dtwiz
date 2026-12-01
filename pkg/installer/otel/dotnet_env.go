package otel

// dotnetServiceEnv returns the environment of a launched .NET service: the
// environment dtwiz runs in without Dynatrace credentials (the local collector
// holds them), plus the plan's variables and the service's OTEL_SERVICE_NAME.
// The environment of the process that was stopped is not reproduced.
func dotnetServiceEnv(parent []string, base map[string]string, serviceName string) []string {
	return goServiceEnv(parent, base, serviceName)
}
