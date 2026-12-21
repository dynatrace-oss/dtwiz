package cmd

import (
	"bytes"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/dynatrace-oss/dtwiz/pkg/installer"
	"github.com/dynatrace-oss/dtwiz/pkg/installer/otel"
	"github.com/dynatrace-oss/dtwiz/pkg/selfmonitoring"
)

// stubWatchIngest replaces the post-install OpenTelemetry watch and returns a
// pointer to the follow-ups it was called with, one per call.
func stubWatchIngest(t *testing.T) *[]installer.FollowUp {
	t.Helper()
	var followUps []installer.FollowUp
	original := watchIngestOtelFn
	watchIngestOtelFn = func(_, _, _ string, followUp installer.FollowUp, _, _ func(installer.WatchSessionResult)) {
		followUps = append(followUps, followUp)
	}
	t.Cleanup(func() { watchIngestOtelFn = original })
	return &followUps
}

// stubStandaloneCredentials points the credential flags at a fake Dynatrace
// server, so that the RunE of a standalone otel-<lang> command passes the
// credential check.
func stubStandaloneCredentials(t *testing.T) {
	t.Helper()
	origEnvironmentFlag, origPlatformTokenFlag, origAccessTokenFlag := environmentFlag, platformTokenFlag, accessTokenFlag
	t.Cleanup(func() {
		environmentFlag, platformTokenFlag, accessTokenFlag = origEnvironmentFlag, origPlatformTokenFlag, origAccessTokenFlag
	})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte("{}"))
	}))
	t.Cleanup(srv.Close)
	environmentFlag, platformTokenFlag, accessTokenFlag = srv.URL, "dt0s16.platform", ""
}

// setInstallDryRun sets installDryRun for the test.
func setInstallDryRun(t *testing.T, dryRun bool) {
	t.Helper()
	original := installDryRun
	installDryRun = dryRun
	t.Cleanup(func() { installDryRun = original })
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
			err := finishStandaloneOtelInstall(installOtelNodeCmd, "https://env.example", "dt0s16.TEST", installer.FollowUp{}, tt.installErr)

			// Assert
			if (err != nil) != tt.wantErr {
				t.Errorf("error = %v, wantErr %v", err, tt.wantErr)
			}
			if len(*watches) != tt.wantWatches {
				t.Errorf("watch calls = %d, want %d", len(*watches), tt.wantWatches)
			}
		})
	}
}

func TestFinishStandaloneOtelInstall_PassesFollowUpToWatch(t *testing.T) {
	// Arrange
	captureInstallEvents(t)
	watches := stubWatchIngest(t)
	setInstallDryRun(t, false)
	want := installer.FollowUp{Title: "Finish instrumenting your Go app", URL: "https://dt-url.net/otel-go"}

	// Act
	err := finishStandaloneOtelInstall(installOtelGoCmd, "https://env.example", "dt0s16.TEST", want, nil)

	// Assert
	if err != nil {
		t.Fatalf("error = %v, want nil", err)
	}
	if len(*watches) != 1 || (*watches)[0] != want {
		t.Errorf("watch follow-ups = %+v, want one call with %+v", *watches, want)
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

func TestInstallOtel_ProjectUnsupportedLanguagePassesFollowUp(t *testing.T) {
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
	rustFollowUp := installer.FollowUp{Title: "Instrument your Rust app", URL: "https://dt-url.net/otel-rust"}
	installOtelCollectorWithProjectFn = func(_, _, _, projectPath string, _ otel.RuntimeID, _ bool) (installer.FollowUp, error) {
		installedProject = projectPath
		return rustFollowUp, nil
	}
	var watchedFollowUp installer.FollowUp
	watchIngestOtelFn = func(_, _, _ string, followUp installer.FollowUp, _, _ func(installer.WatchSessionResult)) {
		watchedFollowUp = followUp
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
	if watchedFollowUp != rustFollowUp {
		t.Errorf("watch got follow-up %+v, want %+v", watchedFollowUp, rustFollowUp)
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

func TestInstallOtelCmd_RuntimeWithoutProjectFailsBeforeCredentials(t *testing.T) {
	// Arrange
	captureEvents(t)
	withCleanCredentialFlags(t)
	t.Setenv("DT_ENVIRONMENT", "")
	t.Setenv("DT_PLATFORM_TOKEN", "")
	origProject, origRuntime := otelProject, otelRuntime
	t.Cleanup(func() { otelProject, otelRuntime = origProject, origRuntime })
	otelProject, otelRuntime = "", "java"

	// Act
	err := installOtelCmd.RunE(installOtelCmd, nil)

	// Assert
	if err == nil || err.Error() != "--runtime requires --project" {
		t.Errorf("error = %v, want %q", err, "--runtime requires --project")
	}
}

func TestRuntimeFlagError_ClassifiedAsConfigError(t *testing.T) {
	tests := []struct {
		name      string
		err       error
		wantField string
	}{
		{"runtime without project", otel.ErrRuntimeRequiresProject, "project"},
		{"more than one value", otel.ErrRuntimeSingleValue, "runtime"},
		{"unknown runtime", &otel.UnknownRuntimeError{Value: "ruby", Valid: otel.ActiveRuntimeIDs()}, "runtime"},
		{"project path not found", errors.New("project path not found: ./nope"), "runtime"},
		{"no markers for the runtime", errors.New("no python project markers in ./web"), "runtime"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Act
			errType, attrs := selfmonitoring.ClassifyError(runtimeFlagError(tt.err))

			// Assert
			if errType != installer.ErrTypeConfigError {
				t.Errorf("error type = %q, want %q", errType, installer.ErrTypeConfigError)
			}
			if attrs["config.missing_fields"] != tt.wantField {
				t.Errorf("attrs = %v, want config.missing_fields=%s", attrs, tt.wantField)
			}
		})
	}
}

func TestInstallOtelCmd_RuntimeErrorReportedAsConfigError(t *testing.T) {
	// Arrange
	events := captureEvents(t)
	withCleanCredentialFlags(t)
	origProject, origRuntime := otelProject, otelRuntime
	t.Cleanup(func() { otelProject, otelRuntime = origProject, origRuntime })
	otelProject, otelRuntime = t.TempDir(), "ruby"

	// Act
	err := installOtelCmd.RunE(installOtelCmd, nil)

	// Assert
	var unknown *otel.UnknownRuntimeError
	if !errors.As(err, &unknown) {
		t.Fatalf("error = %v, want the original unknown runtime error", err)
	}
	if len(*events) != 1 {
		t.Fatalf("expected one event, got %+v", *events)
	}
	event := (*events)[0]
	if event.StepID != selfmonitoring.StepFailed || event.Err != string(installer.ErrTypeConfigError) || event.ExtraProps["config.missing_fields"] != "runtime" {
		t.Errorf("event = %+v, want failed config_error with config.missing_fields=runtime", event)
	}
}

func TestInstallOtelCmd_RuntimeHelpListsAllRuntimes(t *testing.T) {
	// Arrange
	captureEvents(t)
	var buf bytes.Buffer
	installOtelCmd.SetOut(&buf)
	t.Cleanup(func() { installOtelCmd.SetOut(nil) })

	// Act
	installCmd.HelpFunc()(installOtelCmd, nil)

	// Assert
	if line := runtimeUsageLine(buf.String()); !strings.Contains(line, "python, java, nodejs, go, dotnet") {
		t.Errorf("--runtime usage = %q, want all five identifiers; help:\n%s", line, buf.String())
	}
}
