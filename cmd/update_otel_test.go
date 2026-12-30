package cmd

import (
	"testing"

	"github.com/dynatrace-oss/dtwiz/pkg/featureflags"
)

// TestUpdateCmd_OtelRegistered verifies the update otel subcommand is registered.
func TestUpdateCmd_OtelRegistered(t *testing.T) {
	found := false
	for _, c := range updateCmd.Commands() {
		if c.Use == "otel" {
			found = true
			break
		}
	}
	if !found {
		t.Error("expected update otel subcommand to be registered")
	}
}

func TestUpdateOtelCmd_HiddenByDefault(t *testing.T) {
	t.Setenv("DTWIZ_EXPERIMENTAL", "")
	featureflags.ClearCLIOverrideForTest(t, featureflags.Experimental)
	if !updateOtelCmd.Hidden {
		t.Error("expected update otel subcommand to be hidden when experimental is not enabled")
	}
}

func TestUpdateOtelCmd_VisibleWhenExperimental(t *testing.T) {
	featureflags.SetCLIOverrideForTest(t, featureflags.Experimental, true)
	// Simulate what the HelpFunc does: update Hidden based on the flag.
	updateOtelCmd.Hidden = !featureflags.IsEnabled(featureflags.Experimental)
	t.Cleanup(func() { updateOtelCmd.Hidden = true })

	if updateOtelCmd.Hidden {
		t.Error("expected update otel subcommand to be visible when experimental is enabled")
	}
}

func TestUpdateOtelCmd_RunE_BlockedWithoutExperimental(t *testing.T) {
	t.Setenv("DTWIZ_EXPERIMENTAL", "")
	featureflags.ClearCLIOverrideForTest(t, featureflags.Experimental)
	err := updateOtelCmd.RunE(updateOtelCmd, nil)
	if err == nil {
		t.Fatal("expected error when running update otel without experimental flag")
	}
	want := "otel update is an experimental feature; enable it with --experimental or DTWIZ_EXPERIMENTAL=true"
	if err.Error() != want {
		t.Errorf("unexpected error message:\n got:  %s\n want: %s", err.Error(), want)
	}
}
