package cmd

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/dynatrace-oss/dtwiz/pkg/installer"
	"github.com/dynatrace-oss/dtwiz/pkg/selfmonitoring"
)

// stubWatchIngest replaces the post-install watch and returns a pointer to its call count.
func stubWatchIngest(t *testing.T) *int {
	t.Helper()
	calls := 0
	original := watchIngestFn
	watchIngestFn = func(string, string, string, func(installer.WatchSessionResult), func(installer.WatchSessionResult)) installer.WatchSessionResult {
		calls++
		return installer.WatchSessionResult{}
	}
	t.Cleanup(func() { watchIngestFn = original })
	return &calls
}

func TestFinishStandaloneOtelInstall(t *testing.T) {
	tests := []struct {
		name        string
		dryRun      bool
		installErr  error
		wantErr     bool
		wantWatches int
	}{
		{name: "success starts the watch once", wantWatches: 1},
		{name: "dry run does not start the watch", dryRun: true},
		{name: "failure returns the error without a watch", installErr: errors.New("boom"), wantErr: true},
		{name: "cancelled install is a clean exit without a watch", installErr: installer.ErrInstallCancelled},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			captureInstallEvents(t)
			watches := stubWatchIngest(t)
			original := installDryRun
			installDryRun = tt.dryRun
			t.Cleanup(func() { installDryRun = original })

			// Act
			err := finishStandaloneOtelInstall(installOtelNodeCmd, "https://env.example", "dt0s16.TEST", tt.installErr)

			// Assert
			if (err != nil) != tt.wantErr {
				t.Errorf("error = %v, wantErr %v", err, tt.wantErr)
			}
			if *watches != tt.wantWatches {
				t.Errorf("watch calls = %d, want %d", *watches, tt.wantWatches)
			}
		})
	}
}

func TestInstallOtelCmd_HasNoServiceNameFlag(t *testing.T) {
	// Act
	flag := installOtelCmd.Flags().Lookup("service-name")

	// Assert
	if flag != nil {
		t.Error("install otel must not offer --service-name")
	}
}

func TestInstallOtel_ProjectUnsupportedLanguagePassesSlug(t *testing.T) {
	// Arrange
	origEnvironmentFlag, origPlatformTokenFlag, origAccessTokenFlag := environmentFlag, platformTokenFlag, accessTokenFlag
	origProject, origDryRun := otelProject, installDryRun
	origInstall, origWatch := installOtelCollectorWithProjectFn, watchIngestOtelFn
	t.Cleanup(func() {
		environmentFlag, platformTokenFlag, accessTokenFlag = origEnvironmentFlag, origPlatformTokenFlag, origAccessTokenFlag
		otelProject, installDryRun = origProject, origDryRun
		installOtelCollectorWithProjectFn, watchIngestOtelFn = origInstall, origWatch
	})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte("{}"))
	}))
	defer srv.Close()
	environmentFlag, platformTokenFlag, accessTokenFlag = srv.URL, "dt0s16.platform", ""
	otelProject, installDryRun = "./rust-app", false

	var installedProject string
	installOtelCollectorWithProjectFn = func(_, _, _, projectPath string, _ bool) (string, error) {
		installedProject = projectPath
		return "rust", nil
	}
	var watchedSlug string
	watchIngestOtelFn = func(_, _, _, manualLang string, _, _ func(installer.WatchSessionResult)) {
		watchedSlug = manualLang
	}
	events := captureEvents(t)

	// Act
	err := installOtelCmd.RunE(installOtelCmd, nil)

	// Assert
	if err != nil {
		t.Fatalf("RunE() error = %v", err)
	}
	if installedProject != "./rust-app" {
		t.Errorf("installer got project %q, want %q", installedProject, "./rust-app")
	}
	if watchedSlug != "rust" {
		t.Errorf("watch got slug %q, want %q", watchedSlug, "rust")
	}
	completed := false
	for _, event := range *events {
		if event.StepID == selfmonitoring.StepCompleted {
			completed = true
		}
	}
	if !completed {
		t.Errorf("no %q event fired, got %+v", selfmonitoring.StepCompleted, *events)
	}
}
