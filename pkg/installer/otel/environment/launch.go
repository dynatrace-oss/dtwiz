package environment

import (
	"maps"
	"strings"
)

// sensitiveEnv lists environment variables never passed to launched services.
var sensitiveEnv = map[string]bool{
	"DT_ACCESS_TOKEN": true, "DT_PLATFORM_TOKEN": true, "DT_API_TOKEN": true,
	"OTEL_EXPORTER_OTLP_HEADERS": true, "OTEL_EXPORTER_OTLP_TRACES_HEADERS": true,
	"OTEL_EXPORTER_OTLP_METRICS_HEADERS": true, "OTEL_EXPORTER_OTLP_LOGS_HEADERS": true,
}

// isDynatraceToken reports values shaped like Dynatrace API (dt0c01.) or
// platform (dt0s16.) tokens, whatever the variable is called.
func isDynatraceToken(value string) bool {
	return strings.HasPrefix(value, "dt0c01.") || strings.HasPrefix(value, "dt0s16.")
}

// LaunchServiceEnv returns the environment of a launched service, whatever its
// runtime: the parent environment without Dynatrace credentials (the local
// collector holds them), plus the plan's variables and the service's
// OTEL_SERVICE_NAME. The environment of a process that was stopped is not
// reproduced.
func LaunchServiceEnv(parent []string, base map[string]string, serviceName string) []string {
	vars := maps.Clone(base)
	vars["OTEL_SERVICE_NAME"] = serviceName
	env := make([]string, 0, len(parent)+len(vars))
	for _, kv := range parent {
		key, value, _ := strings.Cut(kv, "=")
		if sensitiveEnv[strings.ToUpper(key)] || isDynatraceToken(value) {
			continue
		}
		env = append(env, kv)
	}
	return append(env, FormatEnvVars(vars)...)
}
