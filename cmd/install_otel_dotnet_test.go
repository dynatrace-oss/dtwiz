package cmd

import (
	"testing"
)

func TestInstallOtelDotnetCmd_Flags(t *testing.T) {
	// Act
	project := installOtelDotnetCmd.Flags().Lookup("project")
	serviceName := installOtelDotnetCmd.Flags().Lookup("service-name")

	// Assert
	if project == nil {
		t.Error("expected --project flag")
	}
	if serviceName == nil {
		t.Error("expected --service-name flag")
	}
	if installOtelDotnetCmd.Args == nil {
		t.Error("expected Args validation (cobra.NoArgs)")
	}
}
