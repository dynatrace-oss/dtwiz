package otel

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/dynatrace-oss/dtwiz/pkg/installer"
	"github.com/dynatrace-oss/dtwiz/test/helpers"
)

// countingPlan is an InstrumentationPlan that records whether it was executed
// and returns followUp and err from Execute.
type countingPlan struct {
	runtimeName string
	printed     bool
	executes    int
	followUp    installer.FollowUp
	err         error
}

func (p *countingPlan) Runtime() string { return p.runtimeName }
func (p *countingPlan) PrintPlanSteps() { p.printed = true }
func (p *countingPlan) Execute() (installer.FollowUp, error) {
	p.executes++
	return p.followUp, p.err
}

// planRequest records the arguments createRuntimePlanFn was called with.
type planRequest struct {
	proj  detectedProject
	port  int
	calls int
}

// stubStandalonePlan replaces createRuntimePlanFn and fails the test when the
// collector is touched, because the standalone path must never do that.
func stubStandalonePlan(t *testing.T, plan InstrumentationPlan) *planRequest {
	t.Helper()
	req := &planRequest{}
	orig := createRuntimePlanFn
	createRuntimePlanFn = func(proj detectedProject, port int, _, _, _ string) InstrumentationPlan {
		req.proj, req.port = proj, port
		req.calls++
		return plan
	}
	t.Cleanup(func() { createRuntimePlanFn = orig })

	origCollector := executeCollectorPlanFn
	executeCollectorPlanFn = func(*collectorPlan, string, string, bool) error {
		t.Error("the collector must not be installed by a standalone runtime command")
		return nil
	}
	t.Cleanup(func() { executeCollectorPlanFn = origCollector })
	return req
}

// testRuntime is a standalone runtime without scanning or process detection.
func testRuntime(detect func(roots []string) []detectedProject) standaloneRuntime {
	return standaloneRuntime{
		name:           "Go",
		detect:         detect,
		matchProcesses: func([]ScannedProject) {},
	}
}

// goProjectDir creates a directory that inferRuntimeFromPath reports as Go.
func goProjectDir(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module shop\n\ngo 1.22\n"), 0o600); err != nil {
		t.Fatalf("write go.mod: %v", err)
	}
	return dir
}

func writeCollectorConfig(t *testing.T, home string, httpPort string) {
	t.Helper()
	dir := filepath.Join(home, "opentelemetry")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	cfg := "receivers:\n  otlp:\n    protocols:\n      http:\n        endpoint: 0.0.0.0:" + httpPort + "\n"
	if err := os.WriteFile(filepath.Join(dir, "config.yaml"), []byte(cfg), 0o600); err != nil {
		t.Fatalf("write config: %v", err)
	}
}

func setAutoConfirm(t *testing.T, v bool) {
	t.Helper()
	orig := installer.AutoConfirm
	installer.AutoConfirm = v
	t.Cleanup(func() { installer.AutoConfirm = orig })
}

func TestInstallStandaloneRuntime_DryRunPrintsPlanAndNeverExecutes(t *testing.T) {
	// Arrange
	setupAutoConfirmedTempInstall(t)
	plan := &countingPlan{runtimeName: "Go"}
	stubStandalonePlan(t, plan)
	project := goProjectDir(t)

	// Act
	followUp, err := installStandaloneRuntime(testRuntime(nil), "https://env", "tok", "ptok", "", project, true)

	// Assert
	if err != nil {
		t.Fatalf("error = %v, want nil", err)
	}
	if !followUp.IsZero() {
		t.Errorf("follow-up = %+v on a dry run, want zero", followUp)
	}
	if !plan.printed {
		t.Error("plan steps were not printed")
	}
	if plan.executes != 0 {
		t.Errorf("Execute called %d times on a dry run, want 0", plan.executes)
	}
}

func TestInstallStandaloneRuntime_DeclinedConfirmationReturnsCancelled(t *testing.T) {
	// Arrange
	setupAutoConfirmedTempInstall(t)
	setAutoConfirm(t, false)
	setTestStdin(t, "n\n")
	plan := &countingPlan{runtimeName: "Go"}
	stubStandalonePlan(t, plan)
	project := goProjectDir(t)

	// Act
	followUp, err := installStandaloneRuntime(testRuntime(nil), "https://env", "tok", "ptok", "", project, false)

	// Assert
	if !errors.Is(err, installer.ErrInstallCancelled) {
		t.Fatalf("error = %v, want ErrInstallCancelled", err)
	}
	if !followUp.IsZero() {
		t.Errorf("follow-up = %+v after a declined prompt, want zero", followUp)
	}
	if plan.executes != 0 {
		t.Errorf("Execute called %d times after a declined prompt, want 0", plan.executes)
	}
}

func TestInstallStandaloneRuntime_AutoConfirmSkipsPromptAndExecutes(t *testing.T) {
	// Arrange
	setupAutoConfirmedTempInstall(t)
	plan := &countingPlan{runtimeName: "Go"}
	stubStandalonePlan(t, plan)
	project := goProjectDir(t)

	// Act
	_, err := installStandaloneRuntime(testRuntime(nil), "https://env", "tok", "ptok", "", project, false)

	// Assert
	if err != nil {
		t.Fatalf("error = %v, want nil", err)
	}
	if plan.executes != 1 {
		t.Errorf("Execute called %d times, want 1", plan.executes)
	}
}

func TestInstallStandaloneRuntime_ReturnsPlanFollowUp(t *testing.T) {
	// Arrange
	setupAutoConfirmedTempInstall(t)
	want := installer.FollowUp{Title: "Finish instrumenting your Go app", URL: "https://dt-url.net/otel-go"}
	stubStandalonePlan(t, &countingPlan{runtimeName: "Go", followUp: want})
	project := goProjectDir(t)

	// Act
	got, err := installStandaloneRuntime(testRuntime(nil), "https://env", "tok", "ptok", "", project, false)

	// Assert
	if err != nil {
		t.Fatalf("error = %v, want nil", err)
	}
	if got != want {
		t.Errorf("follow-up = %+v, want %+v", got, want)
	}
}

func TestInstallOtelGo_ClientOnlyReturnsGoFollowUp(t *testing.T) {
	// Arrange
	setupAutoConfirmedTempInstall(t)
	h := newHarness(t)
	h.otelcFails["worker"] = true
	plan, _ := newTwoServicePlan(t)
	stubStandalonePlan(t, plan)
	project := goProjectDir(t)
	want := installer.FollowUp{Title: "Finish instrumenting your Go app", URL: "https://dt-url.net/otel-go"}

	// Act
	var got installer.FollowUp
	var err error
	helpers.CaptureStdout(t, func() { got, err = InstallOtelGo("https://env", "tok", "ptok", "", project, false) })

	// Assert
	if err != nil {
		t.Fatalf("InstallOtelGo() error = %v", err)
	}
	if got != want {
		t.Errorf("returned follow-up = %+v, want %+v", got, want)
	}
}

func TestInstallStandaloneRuntime_ExecuteErrorIsReturned(t *testing.T) {
	// Arrange
	setupAutoConfirmedTempInstall(t)
	wantErr := errors.New("build failed")
	stubStandalonePlan(t, &countingPlan{runtimeName: "Go", err: wantErr})
	project := goProjectDir(t)

	// Act
	_, err := installStandaloneRuntime(testRuntime(nil), "https://env", "tok", "ptok", "", project, false)

	// Assert
	if !errors.Is(err, wantErr) {
		t.Fatalf("error = %v, want %v", err, wantErr)
	}
}

func TestInstallStandaloneRuntime_NilPlanReturnsError(t *testing.T) {
	// Arrange
	setupAutoConfirmedTempInstall(t)
	stubStandalonePlan(t, nil)
	project := goProjectDir(t)

	// Act
	_, err := installStandaloneRuntime(testRuntime(nil), "https://env", "tok", "ptok", "", project, false)

	// Assert
	if err == nil || !strings.Contains(err.Error(), "no Go service found to instrument") {
		t.Fatalf("error = %v, want a no-service error", err)
	}
}

func TestInstallStandaloneRuntime_UsesPortFromExistingCollectorConfig(t *testing.T) {
	// Arrange
	home := setupAutoConfirmedTempInstall(t)
	writeCollectorConfig(t, home, "4320")
	req := stubStandalonePlan(t, &countingPlan{runtimeName: "Go"})
	project := goProjectDir(t)

	// Act
	_, err := installStandaloneRuntime(testRuntime(nil), "https://env", "tok", "ptok", "", project, true)

	// Assert
	if err != nil {
		t.Fatalf("error = %v, want nil", err)
	}
	if req.port != 4320 {
		t.Errorf("plan port = %d, want 4320", req.port)
	}
}

func TestInstallStandaloneRuntime_NoCollectorConfigFallsBackTo4318(t *testing.T) {
	// Arrange
	setupAutoConfirmedTempInstall(t)
	req := stubStandalonePlan(t, &countingPlan{runtimeName: "Go"})
	project := goProjectDir(t)

	// Act
	_, err := installStandaloneRuntime(testRuntime(nil), "https://env", "tok", "ptok", "", project, true)

	// Assert
	if err != nil {
		t.Fatalf("error = %v, want nil", err)
	}
	if req.port != 4318 {
		t.Errorf("plan port = %d, want 4318", req.port)
	}
}

func TestResolveStandaloneProject_MissingPathReturnsError(t *testing.T) {
	// Arrange
	missing := filepath.Join(t.TempDir(), "nope")

	// Act
	_, err := resolveStandaloneProject(testRuntime(nil), missing)

	// Assert
	want := "project path not found: " + missing
	if err == nil || err.Error() != want {
		t.Fatalf("error = %v, want %q", err, want)
	}
}

func TestResolveStandaloneProject_OtherRuntimePathReturnsError(t *testing.T) {
	// Arrange
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "package.json"), []byte("{}"), 0o600); err != nil {
		t.Fatalf("write package.json: %v", err)
	}

	// Act
	_, err := resolveStandaloneProject(testRuntime(nil), dir)

	// Assert
	want := "could not detect Go project at path: " + dir
	if err == nil || err.Error() != want {
		t.Fatalf("error = %v, want %q", err, want)
	}
}

func TestResolveStandaloneProject_ScanWithoutMatchReturnsError(t *testing.T) {
	// Arrange
	rt := testRuntime(func([]string) []detectedProject { return nil })

	// Act
	_, err := resolveStandaloneProject(rt, "")

	// Assert
	if err == nil || err.Error() != "no Go projects detected" {
		t.Fatalf("error = %v, want %q", err, "no Go projects detected")
	}
}

func TestResolveStandaloneProject_ScanOffersOnlyRequestedRuntime(t *testing.T) {
	// Arrange
	rt := testRuntime(func([]string) []detectedProject {
		return []detectedProject{
			{ScannedProject: ScannedProject{Path: "/src/a"}, Runtime: "Go", ModuleName: "a"},
			{ScannedProject: ScannedProject{Path: "/src/b"}, Runtime: "Go", ModuleName: "b"},
		}
	})
	var offered []ScannedProject
	orig := promptProjectSelectionFn
	promptProjectSelectionFn = func(label string, projects []ScannedProject) *ScannedProject {
		if label != "Go" {
			t.Errorf("prompt label = %q, want Go", label)
		}
		offered = projects
		return &projects[1]
	}
	t.Cleanup(func() { promptProjectSelectionFn = orig })

	// Act
	got, err := resolveStandaloneProject(rt, "")

	// Assert
	if err != nil {
		t.Fatalf("error = %v, want nil", err)
	}
	if len(offered) != 2 || offered[0].Path != "/src/a" || offered[1].Path != "/src/b" {
		t.Errorf("offered = %v, want the two Go projects", offered)
	}
	if got.Path != "/src/b" || got.Runtime != "Go" || got.ModuleName != "b" {
		t.Errorf("selected = %+v, want /src/b with module b", got)
	}
}

func TestResolveStandaloneProject_SkippedSelectionReturnsCancelled(t *testing.T) {
	// Arrange
	rt := testRuntime(func([]string) []detectedProject {
		return []detectedProject{{ScannedProject: ScannedProject{Path: "/src/a"}, Runtime: "Go"}}
	})
	orig := promptProjectSelectionFn
	promptProjectSelectionFn = func(string, []ScannedProject) *ScannedProject { return nil }
	t.Cleanup(func() { promptProjectSelectionFn = orig })

	// Act
	_, err := resolveStandaloneProject(rt, "")

	// Assert
	if !errors.Is(err, installer.ErrInstallCancelled) {
		t.Fatalf("error = %v, want ErrInstallCancelled", err)
	}
}

func TestStandaloneWrappers_UseTheirOwnRuntime(t *testing.T) {
	// Arrange
	setupAutoConfirmedTempInstall(t)
	goDir := goProjectDir(t)
	dotnetDir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dotnetDir, "App.csproj"), []byte("<Project/>"), 0o600); err != nil {
		t.Fatalf("write csproj: %v", err)
	}
	tests := []struct {
		name        string
		run         func() error
		wantRuntime string
	}{
		{"InstallOtelGo", func() error { _, err := InstallOtelGo("https://env", "tok", "ptok", "", goDir, true); return err }, "Go"},
		{"InstallOtelDotnet", func() error {
			_, err := InstallOtelDotnet("https://env", "tok", "ptok", "", dotnetDir, true)
			return err
		}, dotNetRuntimeName},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			req := stubStandalonePlan(t, &countingPlan{runtimeName: tt.wantRuntime})

			// Act
			err := tt.run()

			// Assert
			if err != nil {
				t.Fatalf("error = %v, want nil", err)
			}
			if req.proj.Runtime != tt.wantRuntime {
				t.Errorf("plan runtime = %q, want %q", req.proj.Runtime, tt.wantRuntime)
			}
		})
	}
}

func TestStandaloneWrappers_RejectOtherRuntimeProject(t *testing.T) {
	// Arrange
	setupAutoConfirmedTempInstall(t)
	goDir := goProjectDir(t)
	dotnetDir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dotnetDir, "App.csproj"), []byte("<Project/>"), 0o600); err != nil {
		t.Fatalf("write csproj: %v", err)
	}
	tests := []struct {
		name    string
		run     func() error
		wantErr string
	}{
		{"Go rejects .NET project", func() error { _, err := InstallOtelGo("https://env", "tok", "ptok", "", dotnetDir, true); return err }, "could not detect Go project at path"},
		{".NET rejects Go project", func() error { _, err := InstallOtelDotnet("https://env", "tok", "ptok", "", goDir, true); return err }, "could not detect " + dotNetRuntimeName + " project at path"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Act
			err := tt.run()

			// Assert
			if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
				t.Fatalf("error = %v, want it to contain %q", err, tt.wantErr)
			}
		})
	}
}

// The service name flag is accepted but launched services keep the name derived
// from their entrypoint, like otel-python and otel-node. These tests pin that
// behavior so the change that makes the flag effective has to update them.
func TestServiceNameFlag_GoServicesKeepDerivedNames(t *testing.T) {
	tests := []struct {
		name      string
		files     map[string]string
		wantNames []string
	}{
		{
			name:      "one service",
			files:     map[string]string{"cmd/api/main.go": mainSrc},
			wantNames: []string{"api"},
		},
		{
			name:      "three services",
			files:     map[string]string{"cmd/api/main.go": mainSrc, "cmd/worker/main.go": mainSrc, "cmd/jobs/main.go": mainSrc},
			wantNames: []string{"api", "worker", "jobs"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			root := newGoProject(t, tt.files)
			stubGoToolchain(t, true)
			h := newHarness(t)
			plan := buildGoInstrumentationPlan(goDetected(root), testEndpoint)
			if plan == nil {
				t.Fatal("plan is nil")
			}
			recordServiceName(plan, "checkout")

			// Act
			_, err := plan.Execute()

			// Assert
			if err != nil {
				t.Fatalf("Execute error = %v, want nil", err)
			}
			if got := plan.EnvVars["OTEL_SERVICE_NAME"]; got != "checkout" {
				t.Errorf("base OTEL_SERVICE_NAME = %q, want checkout", got)
			}
			for _, name := range tt.wantNames {
				if got := envValue(h.env[name], "OTEL_SERVICE_NAME"); got != name {
					t.Errorf("service %s launched with OTEL_SERVICE_NAME=%q, want %q", name, got, name)
				}
			}
		})
	}
}

func TestServiceNameFlag_DotnetServicesKeepDerivedNames(t *testing.T) {
	// Arrange
	plan := twoServicePlan(t)
	recordServiceName(plan, "checkout")
	launchedEnv := map[string][]string{}
	stubDotnetLaunch(t, func(s DotnetServicePlan, env []string, _ string) (*ManagedProcess, error) {
		launchedEnv[s.Name] = env
		return &ManagedProcess{Name: s.Name, PID: 100}, nil
	})

	// Act
	_, failed := plan.launchServices()

	// Assert
	if len(failed) != 0 {
		t.Fatalf("failed services = %v, want none", failed)
	}
	if got := plan.EnvVars["OTEL_SERVICE_NAME"]; got != "checkout" {
		t.Errorf("base OTEL_SERVICE_NAME = %q, want checkout", got)
	}
	for _, s := range plan.Services {
		if !s.Instrumented {
			continue
		}
		if got := envValue(launchedEnv[s.Name], "OTEL_SERVICE_NAME"); got != s.ServiceName {
			t.Errorf("service %s launched with OTEL_SERVICE_NAME=%q, want %q", s.Name, got, s.ServiceName)
		}
	}
}

func TestRecordServiceName_EmptyValueLeavesPlanUnchanged(t *testing.T) {
	// Arrange
	goPlan := &GoInstrumentationPlan{EnvVars: map[string]string{"A": "1"}}
	dotnetPlan := &DotnetInstrumentationPlan{}

	// Act
	recordServiceName(goPlan, "")
	recordServiceName(dotnetPlan, "")

	// Assert
	if _, ok := goPlan.EnvVars["OTEL_SERVICE_NAME"]; ok {
		t.Error("Go plan got OTEL_SERVICE_NAME for an empty value")
	}
	if dotnetPlan.EnvVars != nil {
		t.Errorf(".NET plan EnvVars = %v, want nil", dotnetPlan.EnvVars)
	}
}

func TestRecordServiceName_GoManualStepsShowTheValue(t *testing.T) {
	// Arrange
	plan := &GoInstrumentationPlan{
		Project:           GoProject{ScannedProject: ScannedProject{Path: "/src/shop"}},
		CollectorEndpoint: "http://127.0.0.1:4318",
		EnvVars:           map[string]string{},
	}
	recordServiceName(plan, "checkout")

	// Act
	out := captureStdout(t, plan.printManualSteps)

	// Assert
	if !strings.Contains(out, `OTEL_SERVICE_NAME="checkout"`) {
		t.Errorf("manual steps = %q, want OTEL_SERVICE_NAME=\"checkout\"", out)
	}
}
