package cmd

import (
	"bytes"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/spf13/cobra"
	"github.com/spf13/pflag"

	"github.com/dynatrace-oss/dtwiz/pkg/featureflags"
	"github.com/dynatrace-oss/dtwiz/pkg/installer"
	"github.com/dynatrace-oss/dtwiz/pkg/selfmonitoring"
)

func TestInstallOtelNodeCmd_Registered(t *testing.T) {
	found := false
	for _, cmd := range installCmd.Commands() {
		if cmd.Use == "otel-node" {
			found = true
			break
		}
	}
	if !found {
		names := make([]string, 0, len(installCmd.Commands()))
		for _, cmd := range installCmd.Commands() {
			names = append(names, cmd.Use)
		}
		t.Errorf("expected otel-node subcommand to be registered, found: %v", names)
	}
}

func TestInstallDockerCmd_Registered(t *testing.T) {
	found := false
	for _, cmd := range installCmd.Commands() {
		if cmd.Use == "docker" {
			found = true
			break
		}
	}
	if !found {
		t.Error("expected docker subcommand to be registered under install")
	}
}

func TestInstallDockerCmd_HiddenByDefault(t *testing.T) {
	featureflags.ClearCLIOverrideForTest(t, featureflags.Experimental)
	if !installDockerCmd.Hidden {
		t.Error("expected docker subcommand to be hidden when experimental is not enabled")
	}
}

func TestInstallDockerCmd_VisibleWhenExperimental(t *testing.T) {
	featureflags.SetCLIOverrideForTest(t, featureflags.Experimental, true)
	// Simulate what the HelpFunc does: update Hidden based on the flag.
	installDockerCmd.Hidden = !featureflags.IsEnabled(featureflags.Experimental)
	t.Cleanup(func() { installDockerCmd.Hidden = true })

	if installDockerCmd.Hidden {
		t.Error("expected docker subcommand to be visible when experimental is enabled")
	}
}

func TestInstallDockerCmd_RunE_BlockedWithoutExperimental(t *testing.T) {
	featureflags.ClearCLIOverrideForTest(t, featureflags.Experimental)
	err := installDockerCmd.RunE(installDockerCmd, nil)
	if err == nil {
		t.Fatal("expected error when running docker without experimental flag")
	}
	want := "docker installation is an experimental feature; enable it with --experimental or DTWIZ_EXPERIMENTAL=true"
	if err.Error() != want {
		t.Errorf("unexpected error message:\n got:  %s\n want: %s", err.Error(), want)
	}
}

func TestInstallAzureCmd_RunE_ValidatesPlatformToken(t *testing.T) {
	origEnvironmentFlag := environmentFlag
	origPlatformTokenFlag := platformTokenFlag
	origAccessTokenFlag := accessTokenFlag
	t.Cleanup(func() {
		environmentFlag = origEnvironmentFlag
		platformTokenFlag = origPlatformTokenFlag
		accessTokenFlag = origAccessTokenFlag
	})

	validationCalled := false
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		validationCalled = true
		if r.URL.Path != "/platform/storage/query/v1/query:verify" {
			t.Fatalf("unexpected request path: %s", r.URL.Path)
		}
		if got := r.Header.Get("Authorization"); got != "Bearer dt0s16.platform" {
			t.Fatalf("Authorization header = %q, want platform bearer token", got)
		}
		w.WriteHeader(http.StatusForbidden)
	}))
	defer srv.Close()

	environmentFlag = srv.URL
	platformTokenFlag = "dt0s16.platform"
	accessTokenFlag = "dt0c01.access"

	err := installAzureCmd.RunE(installAzureCmd, nil)
	if err == nil {
		t.Fatal("expected platform token validation error, got nil")
	}
	if !validationCalled {
		t.Fatal("expected Azure install command to validate the platform token")
	}
}

func TestInstallCloudCmds_RunE_ValidatePlatformToken(t *testing.T) {
	for _, c := range []*cobra.Command{installAWSCmd, installGCPCmd} {
		t.Run(c.Use, func(t *testing.T) { assertRunEValidatesPlatformToken(t, c) })
	}
}

// TestInstallCmd_CancelledSubcommands verifies each install subcommand that
// carries a ErrInstallCancelled guard is actually registered.
//
// Note: these tests verify command registration (structural wiring), not that
// the guard is present in RunE. Testing the real RunE paths requires injectable
// installer dependencies; that is tracked as a separate refactor.
func TestInstallCmd_CancelledSubcommands(t *testing.T) {
	guarded := []string{
		"kubernetes",
		"otel",
		"otel-collector",
		"otel-python",
		"otel-node",
		"otel-java",
		"otel-go",
		"otel-dotnet",
		"aws",
		"aws-lambda",
		"demo",
	}
	registered := map[string]bool{}
	for _, c := range installCmd.Commands() {
		registered[c.Use] = true
	}
	for _, name := range guarded {
		if !registered[name] {
			t.Errorf("expected install subcommand %q to be registered", name)
		}
	}
}

func setHostPropertyFlagForTest(t *testing.T, values ...string) {
	t.Helper()
	f := installOneAgentCmd.Flags().Lookup("host-property")
	for _, v := range values {
		if err := f.Value.Set(v); err != nil {
			t.Fatal(err)
		}
	}
	t.Cleanup(func() {
		_ = f.Value.(pflag.SliceValue).Replace(nil)
		f.Changed = false
	})
}

func TestInstallOneAgentCmd_HostProperty_BlockedWithoutFeatureFlag(t *testing.T) {
	featureflags.SetCLIOverrideForTest(t, featureflags.OneAgentHostProperties, false)
	setHostPropertyFlagForTest(t, "team=payments")

	err := installOneAgentCmd.RunE(installOneAgentCmd, nil)
	if err == nil {
		t.Fatal("expected error when --host-property is used without the feature flag")
	}
	want := "host properties are an experimental feature; enable them with --oneagent-host-properties or DTWIZ_ONEAGENT_HOST_PROPERTIES=true"
	if err.Error() != want {
		t.Errorf("unexpected error message:\n got:  %s\n want: %s", err.Error(), want)
	}
}

func TestInstallOneAgentCmd_HostProperty_InvalidValueRejectedBeforeCredentials(t *testing.T) {
	featureflags.SetCLIOverrideForTest(t, featureflags.OneAgentHostProperties, true)
	// Credentials are set to an unreachable server: reaching credential
	// validation would surface a different error than the validation one.
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Errorf("unexpected network call to %s", r.URL.Path)
	}))
	t.Cleanup(srv.Close)
	t.Setenv("DT_ENVIRONMENT", srv.URL)
	t.Setenv("DT_PLATFORM_TOKEN", "dt0s16.TEST")
	setHostPropertyFlagForTest(t, "team=web shop")

	err := installOneAgentCmd.RunE(installOneAgentCmd, nil)
	if err == nil {
		t.Fatal("expected validation error for a host property containing whitespace")
	}
	if !strings.Contains(err.Error(), `invalid host property "team=web shop"`) {
		t.Errorf("expected validation error naming the value, got: %v", err)
	}
}

func TestInstallOneAgentCmd_HostProperty_HelpVisibility(t *testing.T) {
	help := func() string {
		var buf bytes.Buffer
		installOneAgentCmd.SetOut(&buf)
		t.Cleanup(func() { installOneAgentCmd.SetOut(nil) })
		installCmd.HelpFunc()(installOneAgentCmd, nil)
		return buf.String()
	}

	featureflags.SetCLIOverrideForTest(t, featureflags.OneAgentHostProperties, false)
	if out := help(); strings.Contains(out, "Assign a host property") {
		t.Errorf("expected --host-property hidden when the feature flag is off, got:\n%s", out)
	}

	featureflags.SetCLIOverrideForTest(t, featureflags.OneAgentHostProperties, true)
	if out := help(); !strings.Contains(out, "Assign a host property") {
		t.Errorf("expected --host-property listed when the feature flag is on, got:\n%s", out)
	}
}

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

func TestInstallOtelGoAndDotnetCmds_Flags(t *testing.T) {
	for _, c := range []*cobra.Command{installOtelGoCmd, installOtelDotnetCmd} {
		t.Run(c.Use, func(t *testing.T) {
			// Act
			project := c.Flags().Lookup("project")
			serviceName := c.Flags().Lookup("service-name")

			// Assert
			if project == nil {
				t.Error("expected --project flag")
			}
			if serviceName == nil {
				t.Error("expected --service-name flag")
			}
			if c.Args == nil {
				t.Error("expected Args validation (cobra.NoArgs)")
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
