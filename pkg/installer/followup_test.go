package installer_test

import (
	"testing"

	"github.com/dynatrace-oss/dtwiz/pkg/installer"
)

func TestFollowUpIsZero_ZeroValue(t *testing.T) {
	// Arrange
	var followUp installer.FollowUp

	// Act
	got := followUp.IsZero()

	// Assert
	if !got {
		t.Error("IsZero() = false for the zero value, want true")
	}
}

func TestFollowUpIsZero_WithURL(t *testing.T) {
	// Arrange
	followUp := installer.FollowUp{Title: "Instrument your PHP app", URL: "https://dt-url.net/otel-php"}

	// Act
	got := followUp.IsZero()

	// Assert
	if got {
		t.Error("IsZero() = true for a value with a URL, want false")
	}
}
