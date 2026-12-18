//go:build !windows

package otel

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/dynatrace-oss/dtwiz/test/helpers"
)

// fakePythonScript answers the calls of ensureFrameworkInstrumentations:
// "pip list" prints FAKE_PIP_LIST, "pip install" succeeds, and "-c" (the
// bootstrap query) prints FAKE_QUERY_OUT or fails when FAKE_QUERY_FAIL is set.
const fakePythonScript = `#!/bin/sh
if [ "$1" = "-m" ] && [ "$2" = "pip" ] && [ "$3" = "list" ]; then
  printf '%s' "$FAKE_PIP_LIST"
  exit 0
fi
if [ "$1" = "-m" ] && [ "$2" = "pip" ] && [ "$3" = "install" ]; then
  exit 0
fi
if [ "$1" = "-c" ]; then
  if [ -n "$FAKE_QUERY_FAIL" ]; then
    echo "no detection API" >&2
    exit 1
  fi
  printf '%s\n' "$FAKE_QUERY_OUT"
  exit 0
fi
exit 2
`

// writeFakePython writes fakePythonScript to a temporary directory and returns
// its path and a pip command that runs it.
func writeFakePython(t *testing.T) (string, *pipCommand) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "python")
	if err := os.WriteFile(path, []byte(fakePythonScript), 0o755); err != nil {
		t.Fatalf("write fake python: %v", err)
	}
	return path, &pipCommand{name: path, args: []string{"-m", "pip"}}
}

func TestEnsureFrameworkInstrumentations_Completeness(t *testing.T) {
	baseOnly := `[{"name":"opentelemetry-distro"},{"name":"opentelemetry-instrumentation"}]`
	tests := []struct {
		name         string
		pipList      string
		queryOut     string
		queryFails   bool
		wantComplete bool
	}{
		{
			name:         "bootstrap installed a framework instrumentation",
			pipList:      `[{"name":"opentelemetry-instrumentation"},{"name":"opentelemetry-instrumentation-flask"}]`,
			wantComplete: true,
		},
		{
			name:         "no framework needs an instrumentation",
			pipList:      baseOnly,
			wantComplete: true,
		},
		{
			name:       "needed packages cannot be queried",
			pipList:    baseOnly,
			queryFails: true,
		},
		{
			name:     "packages still missing after the install",
			pipList:  baseOnly,
			queryOut: "opentelemetry-instrumentation-flask==0.50b0",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			python, pip := writeFakePython(t)
			t.Setenv("FAKE_PIP_LIST", tt.pipList)
			t.Setenv("FAKE_QUERY_OUT", tt.queryOut)
			queryFail := ""
			if tt.queryFails {
				queryFail = "1"
			}
			t.Setenv("FAKE_QUERY_FAIL", queryFail)

			// Act
			var complete bool
			var err error
			helpers.CaptureStdout(t, func() { complete, err = ensureFrameworkInstrumentations(python, pip) })

			// Assert
			if err != nil {
				t.Fatalf("ensureFrameworkInstrumentations() error = %v, want nil", err)
			}
			if complete != tt.wantComplete {
				t.Errorf("complete = %v, want %v", complete, tt.wantComplete)
			}
		})
	}
}
