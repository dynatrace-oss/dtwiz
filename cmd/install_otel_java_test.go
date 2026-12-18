package cmd

import (
	"testing"

	"github.com/dynatrace-oss/dtwiz/pkg/installer"
)

func TestInstallOtelJavaCmd_PassesFollowUpToWatch(t *testing.T) {
	tests := []struct {
		name        string
		dryRun      bool
		wantWatches int
	}{
		{name: "real run", wantWatches: 1},
		{name: "dry run", dryRun: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			stubStandaloneCredentials(t)
			setInstallDryRun(t, tt.dryRun)
			want := installer.FollowUp{Title: "Finish instrumenting your Java app", URL: "https://example.com/java"}
			original := installOtelJavaFn
			installOtelJavaFn = func(_, _, _, _ string, _ bool) (installer.FollowUp, error) { return want, nil }
			t.Cleanup(func() { installOtelJavaFn = original })
			watches := stubWatchIngest(t)
			captureEvents(t)

			// Act
			err := installOtelJavaCmd.RunE(installOtelJavaCmd, nil)

			// Assert
			if err != nil {
				t.Fatalf("RunE() error = %v", err)
			}
			if len(*watches) != tt.wantWatches {
				t.Fatalf("watch calls = %d, want %d", len(*watches), tt.wantWatches)
			}
			if tt.wantWatches == 1 && (*watches)[0] != want {
				t.Errorf("watch follow-up = %+v, want %+v", (*watches)[0], want)
			}
		})
	}
}
