package environment

import (
	"strings"
	"testing"
)

const testEndpoint = "http://127.0.0.1:4318"

func TestLaunchServiceEnv_NoTokensAndLocalCollector(t *testing.T) {
	parent := []string{"PATH=/bin", "MY_CI_SECRET=dt0s16.abc.def", "DT_PLATFORM_TOKEN=dt0s16.secret", "DT_ACCESS_TOKEN=dt0c01.x",
		"OTEL_EXPORTER_OTLP_HEADERS=Authorization=Api-Token%20abc", "OTEL_SERVICE_NAME=old"}
	base := map[string]string{
		"OTEL_SERVICE_NAME": "shop", "OTEL_EXPORTER_OTLP_ENDPOINT": testEndpoint,
		"OTEL_EXPORTER_OTLP_PROTOCOL": "http/protobuf", "OTEL_EXPORTER_OTLP_METRICS_TEMPORALITY_PREFERENCE": "delta",
	}
	env := LaunchServiceEnv(parent, base, "api")
	joined := "\n" + strings.Join(env, "\n") + "\n"
	for _, want := range []string{"\nOTEL_SERVICE_NAME=api\n", "\nOTEL_EXPORTER_OTLP_ENDPOINT=" + testEndpoint + "\n",
		"\nOTEL_EXPORTER_OTLP_PROTOCOL=http/protobuf\n", "\nOTEL_EXPORTER_OTLP_METRICS_TEMPORALITY_PREFERENCE=delta\n", "\nPATH=/bin\n"} {
		if !strings.Contains(joined, want) {
			t.Fatalf("env should contain %q: %v", strings.TrimSpace(want), env)
		}
	}
	for _, banned := range []string{"DT_PLATFORM_TOKEN", "DT_ACCESS_TOKEN", "OTEL_EXPORTER_OTLP_HEADERS", "dt0s16", "Api-Token"} {
		if strings.Contains(joined, banned) {
			t.Fatalf("env must not contain %q: %v", banned, env)
		}
	}
	if base["OTEL_SERVICE_NAME"] != "shop" {
		t.Fatal("LaunchServiceEnv must not mutate the base map")
	}
}

func TestLaunchServiceEnv_DistinctServiceNamesAndBaseUntouched(t *testing.T) {
	// Arrange
	base := map[string]string{"A": "1"}

	// Act
	a := LaunchServiceEnv(nil, base, "Order")
	b := LaunchServiceEnv(nil, base, "Delivery")

	// Assert
	if !strings.Contains(strings.Join(a, "\n"), "OTEL_SERVICE_NAME=Order") || !strings.Contains(strings.Join(b, "\n"), "OTEL_SERVICE_NAME=Delivery") {
		t.Errorf("service names not distinct: %v / %v", a, b)
	}
	if _, ok := base["OTEL_SERVICE_NAME"]; ok {
		t.Error("base map was modified")
	}
}

func TestLaunchServiceEnv_PreviousProcessEnvironmentNotRestored(t *testing.T) {
	// Arrange: dtwiz's own environment has no PORT; a previous process had PORT=5001, which dtwiz cannot know.
	parent := []string{"PATH=/bin"}

	// Act
	got := strings.Join(LaunchServiceEnv(parent, map[string]string{}, "Order"), "\n")

	// Assert
	if strings.Contains(got, "PORT=") {
		t.Errorf("environment contains PORT:\n%s", got)
	}
}
