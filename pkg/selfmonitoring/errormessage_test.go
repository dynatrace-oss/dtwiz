package selfmonitoring_test

import (
	"errors"
	"os"
	"strings"
	"testing"

	"github.com/dynatrace-oss/dtwiz/pkg/selfmonitoring"
)

func TestSanitizeErrorMessage_Nil(t *testing.T) {
	// Arrange / Act
	got := selfmonitoring.SanitizeErrorMessage(nil)

	// Assert
	if got != "" {
		t.Errorf("SanitizeErrorMessage(nil) = %q, want empty", got)
	}
}

func TestSanitizeErrorMessage_KeepsPlainMessage(t *testing.T) {
	// Arrange
	err := errors.New("helm install failed: Kubernetes cluster unreachable")

	// Act
	got := selfmonitoring.SanitizeErrorMessage(err)

	// Assert
	if got != err.Error() {
		t.Errorf("SanitizeErrorMessage() = %q, want %q", got, err.Error())
	}
}

func TestSanitizeErrorMessage_RedactsSecrets(t *testing.T) {
	secrets := map[string]string{
		"platform token":   "request failed with dt0s16.ABCDEF12.0123456789ABCDEF0123456789ABCDEF",
		"classic token":    "Api-Token dt0c01.ABCDEF12.0123456789ABCDEF0123456789ABCDEF rejected",
		"bearer header":    "Authorization: Bearer eyJhbGciOiJIUzI1NiJ9.payload.sig",
		"key=value":        "curl: token=s3cr3tvalue failed",
		"json password":    `config {"password": "hunter2"} invalid`,
		"api key variable": "API_KEY=abcdef123456 not accepted",
	}
	leaks := map[string]string{
		"platform token":   "0123456789ABCDEF",
		"classic token":    "0123456789ABCDEF",
		"bearer header":    "eyJhbGciOiJIUzI1NiJ9",
		"key=value":        "s3cr3tvalue",
		"json password":    "hunter2",
		"api key variable": "abcdef123456",
	}
	for name, msg := range secrets {
		t.Run(name, func(t *testing.T) {
			// Arrange
			err := errors.New(msg)

			// Act
			got := selfmonitoring.SanitizeErrorMessage(err)

			// Assert
			if strings.Contains(got, leaks[name]) {
				t.Errorf("SanitizeErrorMessage() = %q, still contains the secret", got)
			}
			if !strings.Contains(got, "[redacted]") {
				t.Errorf("SanitizeErrorMessage() = %q, want a [redacted] marker", got)
			}
		})
	}
}

func TestSanitizeErrorMessage_ShortensHomeDir(t *testing.T) {
	// Arrange
	home, err := os.UserHomeDir()
	if err != nil || home == "" || home == string(os.PathSeparator) {
		t.Skip("no usable home directory")
	}
	in := errors.New("open " + home + "/project/go.mod: permission denied")

	// Act
	got := selfmonitoring.SanitizeErrorMessage(in)

	// Assert
	if strings.Contains(got, home) {
		t.Errorf("SanitizeErrorMessage() = %q, still contains the home directory", got)
	}
	if !strings.Contains(got, "~/project/go.mod") {
		t.Errorf("SanitizeErrorMessage() = %q, want the path under ~", got)
	}
}

func TestSanitizeErrorMessage_KeepsLongMessageWhole(t *testing.T) {
	// Arrange
	msg := strings.Repeat("x", 5000)

	// Act
	got := selfmonitoring.SanitizeErrorMessage(errors.New(msg))

	// Assert
	if got != msg {
		t.Errorf("SanitizeErrorMessage() changed a long message: got %d chars, want %d", len(got), len(msg))
	}
}
