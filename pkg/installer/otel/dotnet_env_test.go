package otel

import (
	"strings"
	"testing"
)

func TestDotnetServiceEnv(t *testing.T) {
	// Arrange
	parent := []string{
		"PATH=/bin", "DT_PLATFORM_TOKEN=dt0s16.abc.def", "OTEL_EXPORTER_OTLP_HEADERS=Authorization=Api-Token x",
		"MY_COPY=dt0c01.leaked", "HOME=/home/u",
	}
	base := map[string]string{
		"CORECLR_ENABLE_PROFILING":    "1",
		"OTEL_EXPORTER_OTLP_ENDPOINT": "http://127.0.0.1:4318",
	}

	// Act
	got := dotnetServiceEnv(parent, base, "Order")

	// Assert
	joined := "\n" + strings.Join(got, "\n") + "\n"
	for _, want := range []string{"\nPATH=/bin\n", "\nHOME=/home/u\n", "\nCORECLR_ENABLE_PROFILING=1\n",
		"\nOTEL_EXPORTER_OTLP_ENDPOINT=http://127.0.0.1:4318\n", "\nOTEL_SERVICE_NAME=Order\n"} {
		if !strings.Contains(joined, want) {
			t.Errorf("environment missing %q:\n%s", want, joined)
		}
	}
	for _, leaked := range []string{"dt0s16.", "dt0c01.", "Api-Token", "DT_PLATFORM_TOKEN", "OTEL_EXPORTER_OTLP_HEADERS"} {
		if strings.Contains(joined, leaked) {
			t.Errorf("environment contains %q:\n%s", leaked, joined)
		}
	}
}

func TestDotnetServiceEnv_DistinctServiceNamesAndBaseUntouched(t *testing.T) {
	// Arrange
	base := map[string]string{"A": "1"}

	// Act
	a := dotnetServiceEnv(nil, base, "Order")
	b := dotnetServiceEnv(nil, base, "Delivery")

	// Assert
	if !strings.Contains(strings.Join(a, "\n"), "OTEL_SERVICE_NAME=Order") || !strings.Contains(strings.Join(b, "\n"), "OTEL_SERVICE_NAME=Delivery") {
		t.Errorf("service names not distinct: %v / %v", a, b)
	}
	if _, ok := base["OTEL_SERVICE_NAME"]; ok {
		t.Error("base map was modified")
	}
}

func TestDotnetServiceEnv_PreviousProcessEnvironmentNotRestored(t *testing.T) {
	// Arrange: dtwiz's own environment has no PORT; a previous process had PORT=5001, which dtwiz cannot know.
	parent := []string{"PATH=/bin"}

	// Act
	got := strings.Join(dotnetServiceEnv(parent, map[string]string{}, "Order"), "\n")

	// Assert
	if strings.Contains(got, "PORT=") {
		t.Errorf("environment contains PORT:\n%s", got)
	}
}
