package cmd

import (
	"testing"
)

func TestInstallOtelGoCmd_Flags(t *testing.T) {
	// Act
	project := installOtelGoCmd.Flags().Lookup("project")
	serviceName := installOtelGoCmd.Flags().Lookup("service-name")

	// Assert
	if project == nil {
		t.Error("expected --project flag")
	}
	if serviceName == nil {
		t.Error("expected --service-name flag")
	}
	if installOtelGoCmd.Args == nil {
		t.Error("expected Args validation (cobra.NoArgs)")
	}
}
