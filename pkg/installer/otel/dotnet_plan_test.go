package otel

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/dynatrace-oss/dtwiz/pkg/installer"
	"github.com/dynatrace-oss/dtwiz/pkg/installer/otel/dotnet"
	"github.com/dynatrace-oss/dtwiz/test/helpers"
)

const testLogDir = "/test/home/.opentelemetry/dotnet-logs"

// stubLogDir makes the log directory shown in the preview independent of the real home.
func stubLogDir(t *testing.T) {
	t.Helper()
	old := dotnetLogDirFn
	dotnetLogDirFn = func() (string, error) { return testLogDir, nil }
	t.Cleanup(func() { dotnetLogDirFn = old })
}

const testCollectorEndpoint = "http://127.0.0.1:4318"

const (
	dotNetWebNet10 = `<Project Sdk="Microsoft.NET.Sdk.Web"><PropertyGroup><TargetFramework>net10.0</TargetFramework></PropertyGroup></Project>`
	dotNetExe48    = `<Project Sdk="Microsoft.NET.Sdk"><PropertyGroup><OutputType>Exe</OutputType><TargetFramework>net48</TargetFramework></PropertyGroup></Project>`
)

// fakeDotnetInstaller records calls and returns canned results.
type fakeDotnetInstaller struct {
	platformErr error
	installed   string
	result      dotnet.Result
	installErr  error
	installs    int
	trace       *[]string
}

func (f *fakeDotnetInstaller) Archive() (dotnet.Archive, error) {
	if f.platformErr != nil {
		return dotnet.Archive{}, f.platformErr
	}
	return dotnet.SelectArchive("linux", "amd64", "glibc")
}

func (f *fakeDotnetInstaller) ActivationEnv() (map[string]string, error) {
	a, err := f.Archive()
	if err != nil {
		return nil, err
	}
	return dotnet.ActivationEnv("/home/u/.opentelemetry/dotnet", a), nil
}

func (f *fakeDotnetInstaller) Install(context.Context) (dotnet.Result, error) {
	f.installs++
	if f.trace != nil {
		*f.trace = append(*f.trace, "install")
	}
	return f.result, f.installErr
}
func (f *fakeDotnetInstaller) Installed() (string, bool) { return f.installed, f.installed != "" }

// stubDotnetInstaller makes plan building use fake.
const runtimes10 = "Microsoft.AspNetCore.App 10.0.1 [/usr/share/dotnet/shared/Microsoft.AspNetCore.App]\n" +
	"Microsoft.NETCore.App 10.0.1 [/usr/share/dotnet/shared/Microsoft.NETCore.App]\n"

// stubDotNet replaces the dotnet lookup and runtime listing for one test.
func stubDotNet(t *testing.T, found bool, listOut string, listErr error) {
	t.Helper()
	oldLook, oldList := dotnet.LookPathFn, dotnet.ListRuntimesFn
	t.Cleanup(func() { dotnet.LookPathFn, dotnet.ListRuntimesFn = oldLook, oldList })
	dotnet.LookPathFn = func(string) (string, error) {
		if !found {
			return "", errors.New("not found")
		}
		return "/usr/bin/dotnet", nil
	}
	dotnet.ListRuntimesFn = func() (string, error) { return listOut, listErr }
}

func stubDotnetInstaller(t *testing.T, fake *fakeDotnetInstaller) {
	t.Helper()
	old := dotnetNewInstallerFn
	t.Cleanup(func() { dotnetNewInstallerFn = old })
	dotnetNewInstallerFn = func() (dotnetInstaller, error) { return fake, nil }
}

func dotnetProject(dir string) detectedProject {
	return detectedProject{ScannedProject: ScannedProject{Path: dir}, Runtime: dotNetRuntimeName}
}

// withStdin makes reads from os.Stdin return input.
func withStdin(t *testing.T, input string) {
	t.Helper()
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.WriteString(input); err != nil {
		t.Fatal(err)
	}
	w.Close()
	orig := os.Stdin
	os.Stdin = r
	t.Cleanup(func() { os.Stdin = orig; r.Close() })
}

// plainTerminal makes the terminal look like one without hyperlink support.
func plainTerminal(t *testing.T) {
	t.Helper()
	for _, v := range []string{"TERM_PROGRAM", "WT_SESSION", "VTE_VERSION"} {
		t.Setenv(v, "")
	}
}

const walkthroughBlock = "  For manual instrumentation follow: Instrument your .NET app:\n    https://dt-url.net/otel-dotnet\n"

// captureAll returns what fn printed to stdout and through the colored status lines.
func captureAll(t *testing.T, fn func()) string {
	t.Helper()
	var colored string
	plain := helpers.CaptureStdout(t, func() { colored = helpers.CaptureOutput(t, fn) })
	return plain + "\n" + colored
}

func listTree(t *testing.T, dir string) string {
	t.Helper()
	var sb strings.Builder
	_ = filepath.Walk(dir, func(p string, info fs.FileInfo, err error) error {
		if err == nil {
			sb.WriteString(p + "|" + info.ModTime().String() + ";")
		}
		return nil
	})
	return sb.String()
}

func TestBuildDotnetInstrumentationPlan_MixedServices(t *testing.T) {
	// Arrange
	dir := t.TempDir()
	writeDotNetFile(t, dir, "Api/Api.csproj", dotNetWebNet10)
	writeDotNetFile(t, dir, "Legacy/Legacy.csproj", dotNetExe48)
	stubDotNet(t, true, runtimes10, nil)
	stubDotnetInstaller(t, &fakeDotnetInstaller{})
	stubLogDir(t)

	// Act
	plan := buildDotnetInstrumentationPlan(dotnetProject(dir), testCollectorEndpoint)
	out := helpers.CaptureStdout(t, plan.PrintPlanSteps)

	// Assert
	if plan.ManualReason != "" {
		t.Fatalf("ManualReason = %q, want empty", plan.ManualReason)
	}
	launch := "dotnet " + filepath.Join("Api", "bin", "Debug", "net10.0", "Api.dll") + "  (service: Api)"
	for _, want := range []string{
		"Project: " + dir,
		"Download opentelemetry-dotnet-instrumentation-linux-glibc-x64.zip to ",
		"Verify sha256 against checksums.txt",
		"Build (without instrumentation):",
		"dotnet build " + filepath.Join("Api", "Api.csproj"),
		launch,
		"Every service listed above is launched, whether or not it is running now.",
		"Output of the services and of the instrumentation goes to " + testLogDir,
		"Skipped: Legacy (.NET Framework, not supported yet)",
		"Services that are not instrumented automatically are not built or launched; manual steps are printed after the run.",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("preview missing %q:\n%s", want, out)
		}
	}
	if strings.Contains(out, "CORECLR_ENABLE_PROFILING") || strings.Contains(out, "Environment:") {
		t.Errorf("the preview must not list the environment variables:\n%s", out)
	}
	if plan.EnvVars["CORECLR_ENABLE_PROFILING"] != "1" || plan.EnvVars["OTEL_EXPORTER_OTLP_ENDPOINT"] != testCollectorEndpoint {
		t.Errorf("the plan environment lost its activation or endpoint variables: %v", plan.EnvVars)
	}
	if strings.Contains(out, "Legacy.csproj") || strings.Contains(out, "Legacy.dll") {
		t.Errorf("an unsupported service must have no launch line:\n%s", out)
	}
	if strings.Contains(out, "not performed yet") || strings.Contains(out, "launch profiles") {
		t.Errorf("no not-performed-yet line and no launch-profile line expected without running processes:\n%s", out)
	}
	if strings.Contains(out, "No running") || strings.Contains(out, "Stop running processes") {
		t.Errorf("no stop line expected without running processes:\n%s", out)
	}
}

func TestBuildDotnetInstrumentationPlan_TwoServicesWithRunningProcesses(t *testing.T) {
	// Arrange
	dir := t.TempDir()
	writeDotNetFile(t, dir, "Frontend/Frontend.csproj", dotNetWebNet10)
	writeDotNetFile(t, dir, "Order/Order.csproj", dotNetWebNet10)
	stubDotNet(t, true, runtimes10, nil)
	stubDotnetInstaller(t, &fakeDotnetInstaller{})
	proj := dotnetProject(dir)
	proj.RunningProcessIDs = []int{4121, 4188}

	// Act
	plan := buildDotnetInstrumentationPlan(proj, testCollectorEndpoint)
	out := helpers.CaptureStdout(t, plan.PrintPlanSteps)

	// Assert
	for _, want := range []string{
		"Stop running processes (PIDs: 4121, 4188) and their dotnet run/watch parents",
		"(service: Frontend)",
		"(service: Order)",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("preview missing %q:\n%s", want, out)
		}
	}
	if strings.Contains(out, "CORECLR_ENABLE_PROFILING") {
		t.Errorf("the preview must not list the environment variables:\n%s", out)
	}
	if strings.Contains(out, "OTEL_SERVICE_NAME") {
		t.Errorf("the service name belongs on the launch lines, not in the shared environment:\n%s", out)
	}
	steps := []string{"Download", "Verify sha256", "Stop running processes", "Build (without instrumentation)", "Launch:"}
	last := -1
	for _, step := range steps {
		at := strings.Index(out, step)
		if at < 0 || at < last {
			t.Fatalf("step %q is missing or out of order (want %v):\n%s", step, steps, out)
		}
		last = at
	}
}

// markBuilt writes a built library and its runtime configuration for the Api service and dates them.
func markBuilt(t *testing.T, dir string, when time.Time) {
	t.Helper()
	writeDotNetFile(t, dir, "Api/bin/Debug/net10.0/Api.dll", "dll")
	writeDotNetFile(t, dir, "Api/bin/Debug/net10.0/Api.runtimeconfig.json", "{}")
	for _, f := range []string{"Api/bin/Debug/net10.0/Api.dll", "Api/bin/Debug/net10.0/Api.runtimeconfig.json"} {
		if err := os.Chtimes(filepath.Join(dir, filepath.FromSlash(f)), when, when); err != nil {
			t.Fatal(err)
		}
	}
}

func dateSources(t *testing.T, dir string, when time.Time) {
	t.Helper()
	if err := os.Chtimes(filepath.Join(dir, "Api", "Api.csproj"), when, when); err != nil {
		t.Fatal(err)
	}
}

func TestBuildDotnetInstrumentationPlan_ExistingBuildNeedsNoBuildStep(t *testing.T) {
	// Arrange
	dir := t.TempDir()
	writeDotNetFile(t, dir, "Api/Api.csproj", dotNetWebNet10)
	old := time.Now().Add(-2 * time.Hour)
	dateSources(t, dir, old)
	markBuilt(t, dir, old.Add(time.Hour))
	stubDotNet(t, true, runtimes10, nil)
	stubDotnetInstaller(t, &fakeDotnetInstaller{})

	// Act
	plan := buildDotnetInstrumentationPlan(dotnetProject(dir), testCollectorEndpoint)
	out := helpers.CaptureStdout(t, plan.PrintPlanSteps)

	// Assert
	if strings.Contains(out, "Build (without instrumentation)") || strings.Contains(out, "dotnet build") {
		t.Errorf("an existing current build needs no build step:\n%s", out)
	}
	if want := "dotnet " + filepath.Join("Api", "bin", "Debug", "net10.0", "Api.dll") + "  (service: Api, existing build)"; !strings.Contains(out, want) {
		t.Errorf("preview missing %q:\n%s", want, out)
	}
}

func TestBuildDotnetInstrumentationPlan_SourcesNewerThanBuildAreRebuilt(t *testing.T) {
	// Arrange
	dir := t.TempDir()
	writeDotNetFile(t, dir, "Api/Api.csproj", dotNetWebNet10)
	now := time.Now()
	markBuilt(t, dir, now.Add(-2*time.Hour))
	dateSources(t, dir, now.Add(-time.Hour))
	stubDotNet(t, true, runtimes10, nil)
	stubDotnetInstaller(t, &fakeDotnetInstaller{})

	// Act
	plan := buildDotnetInstrumentationPlan(dotnetProject(dir), testCollectorEndpoint)
	out := helpers.CaptureStdout(t, plan.PrintPlanSteps)

	// Assert
	want := "dotnet build " + filepath.Join("Api", "Api.csproj") + "  (sources changed since the last build)"
	if !strings.Contains(out, want) {
		t.Errorf("preview missing %q:\n%s", want, out)
	}
	if strings.Contains(out, "existing build") {
		t.Errorf("a stale build must not be marked as an existing build:\n%s", out)
	}
}

func TestBuildDotnetInstrumentationPlan_OnlyServicesWithoutBuildAreBuilt(t *testing.T) {
	// Arrange
	dir := t.TempDir()
	writeDotNetFile(t, dir, "Api/Api.csproj", dotNetWebNet10)
	writeDotNetFile(t, dir, "Web/Web.csproj", dotNetWebNet10)
	old := time.Now().Add(-2 * time.Hour)
	for _, f := range []string{"Api/Api.csproj", "Web/Web.csproj"} {
		if err := os.Chtimes(filepath.Join(dir, filepath.FromSlash(f)), old, old); err != nil {
			t.Fatal(err)
		}
	}
	markBuilt(t, dir, old.Add(time.Hour))
	stubDotNet(t, true, runtimes10, nil)
	stubDotnetInstaller(t, &fakeDotnetInstaller{})

	// Act
	plan := buildDotnetInstrumentationPlan(dotnetProject(dir), testCollectorEndpoint)
	out := helpers.CaptureStdout(t, plan.PrintPlanSteps)

	// Assert
	if !strings.Contains(out, "dotnet build "+filepath.Join("Web", "Web.csproj")) || strings.Contains(out, "dotnet build "+filepath.Join("Api", "Api.csproj")) {
		t.Errorf("only Web needs a build:\n%s", out)
	}
}

func TestBuildDotnetInstrumentationPlan_InstalledVersionShown(t *testing.T) {
	// Arrange
	dir := t.TempDir()
	writeDotNetFile(t, dir, "Api/Api.csproj", dotNetWebNet10)
	stubDotNet(t, true, runtimes10, nil)
	stubDotnetInstaller(t, &fakeDotnetInstaller{installed: "1.19.0"})

	// Act
	plan := buildDotnetInstrumentationPlan(dotnetProject(dir), testCollectorEndpoint)
	out := helpers.CaptureStdout(t, plan.PrintPlanSteps)

	// Assert
	if !strings.Contains(out, "Use installed OpenTelemetry .NET instrumentation 1.19.0 in") {
		t.Errorf("preview should show the installed version:\n%s", out)
	}
	for _, unwanted := range []string{"Download ", "Verify sha256", "newer release"} {
		if strings.Contains(out, unwanted) {
			t.Errorf("an installed version needs no %q line:\n%s", unwanted, out)
		}
	}
}

func TestBuildDotnetInstrumentationPlan_ManualOutcomes(t *testing.T) {
	tests := []struct {
		name       string
		files      map[string]string
		dotnet     bool
		runtimes   string
		platform   error
		wantReason string
		wantInOut  []string
	}{
		{name: "dotnet missing",
			files:      map[string]string{"Api/Api.csproj": dotNetWebNet10},
			wantReason: ".NET is not installed",
			wantInOut:  []string{"Skipped: Api (.NET is not installed)", dotnet.DownloadURL}},
		{name: "runtime missing for every service",
			files: map[string]string{"Api/Api.csproj": dotNetWebNet10}, dotnet: true,
			runtimes:   "Microsoft.NETCore.App 6.0.30 [/x]\n",
			wantReason: "none of the services can be instrumented automatically",
			wantInOut:  []string{"Skipped: Api (requires .NET 10 runtime, not installed (found .NET 6))"}},
		{name: "service below the instrumentation's minimum runtime",
			files: map[string]string{"Api/Api.csproj": strings.ReplaceAll(dotNetWebNet10, "net10.0", "net8.0")}, dotnet: true,
			runtimes:   "Microsoft.NETCore.App 8.0.4 [/x]\n",
			wantReason: "none of the services can be instrumented automatically",
			wantInOut:  []string{"Skipped: Api (targets .NET 8, the instrumentation needs .NET 10 or newer)"}},
		{name: "all services unsupported",
			files: map[string]string{"Legacy/Legacy.csproj": dotNetExe48}, dotnet: true, runtimes: runtimes10,
			wantReason: "none of the services can be instrumented automatically",
			wantInOut:  []string{"Skipped: Legacy (.NET Framework, not supported yet)"}},
		{name: "library only",
			files: map[string]string{"Lib.csproj": dotNetLib}, dotnet: true, runtimes: runtimes10,
			wantReason: "no runnable .NET service was found in the project"},
		{name: "unsupported platform",
			files: map[string]string{"Api/Api.csproj": dotNetWebNet10}, dotnet: true, runtimes: runtimes10,
			platform:   &dotnet.UnsupportedPlatformError{Reason: "macOS on amd64 (Intel)"},
			wantReason: "macOS on amd64 (Intel) is not supported"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			plainTerminal(t)
			dir := t.TempDir()
			for rel, content := range tt.files {
				writeDotNetFile(t, dir, rel, content)
			}
			stubDotNet(t, tt.dotnet, tt.runtimes, nil)
			fake := &fakeDotnetInstaller{platformErr: tt.platform}
			stubDotnetInstaller(t, fake)

			// Act
			plan := buildDotnetInstrumentationPlan(dotnetProject(dir), testCollectorEndpoint)
			out := helpers.CaptureStdout(t, plan.PrintPlanSteps)
			execOut := helpers.CaptureStdout(t, func() {
				if _, err := plan.Execute(); err != nil {
					t.Errorf("Execute() error = %v, want nil for a manual outcome", err)
				}
			})

			// Assert
			if !strings.Contains(plan.ManualReason, tt.wantReason) {
				t.Errorf("ManualReason = %q, want it to contain %q", plan.ManualReason, tt.wantReason)
			}
			for _, want := range append(tt.wantInOut, "Method:  manual", "can't be instrumented automatically") {
				if !strings.Contains(out+execOut, want) {
					t.Errorf("output missing %q:\n%s%s", want, out, execOut)
				}
			}
			if fake.installs != 0 {
				t.Errorf("Install called %d times, want 0 for a manual outcome", fake.installs)
			}
			head := "  Project " + plan.Project.Path + " can't be instrumented automatically"
			if plan.ManualReason == dotnetGenericManualReason {
				if !strings.Contains(execOut, head+":\n") {
					t.Errorf("the outcome must introduce the per-service reasons:\n%s", execOut)
				}
			} else if !strings.Contains(execOut, head+": "+plan.ManualReason+".\n") {
				t.Errorf("the outcome must state the reason:\n%s", execOut)
			}
			if !strings.Contains(execOut, walkthroughBlock) {
				t.Errorf("the walkthrough must follow:\n%s", execOut)
			}
			for _, want := range []string{
				"To send telemetry through the local collector (" + testCollectorEndpoint + "), set these environment variables for your application:",
				`export OTEL_EXPORTER_OTLP_ENDPOINT="` + testCollectorEndpoint + `"`,
				`export OTEL_EXPORTER_OTLP_PROTOCOL="http/protobuf"`,
				`export OTEL_EXPORTER_OTLP_METRICS_TEMPORALITY_PREFERENCE="delta"`,
			} {
				if !strings.Contains(execOut, want) {
					t.Errorf("manual steps missing %q:\n%s", want, execOut)
				}
			}
			for _, leaked := range []string{"CORECLR_", "DOTNET_STARTUP_HOOKS", "OTEL_SERVICE_NAME", "_EXPORTER=", "HEADERS", "dt0s16.", "dt0c01."} {
				if strings.Contains(execOut, leaked) {
					t.Errorf("manual steps must not contain %q:\n%s", leaked, execOut)
				}
			}
		})
	}
}

func TestDotnetPlanPrintPlanSteps_CreatesNothingAndShowsNoCredential(t *testing.T) {
	// Arrange
	dir := t.TempDir()
	writeDotNetFile(t, dir, "Api/Api.csproj", dotNetWebNet10)
	stubDotNet(t, true, runtimes10, nil)
	stubDotnetInstaller(t, &fakeDotnetInstaller{})
	t.Setenv("DT_PLATFORM_TOKEN", "dt0s16.SECRETVALUE")
	plan := buildDotnetInstrumentationPlan(dotnetProject(dir), testCollectorEndpoint)
	before := listTree(t, dir)

	// Act
	out := helpers.CaptureStdout(t, plan.PrintPlanSteps)

	// Assert
	if after := listTree(t, dir); after != before {
		t.Errorf("project files changed:\nbefore %s\nafter  %s", before, after)
	}
	if strings.Contains(out, "SECRETVALUE") {
		t.Errorf("preview leaks a credential:\n%s", out)
	}
}

// dotnetExecution records what Execute does through the stubbed seams.
type dotnetExecution struct {
	trace   []string
	crashed map[string]bool // services whose process exited during start-up
	failed  map[string]bool // services whose launch returns an error
}

// stubDotnetExecution replaces stop, build, launch and summary with recorders.
func stubDotnetExecution(t *testing.T) *dotnetExecution {
	t.Helper()
	oldStop, oldList, oldParents := dotnetStopProcessesFn, listProcessesFn, dotnetParentPIDsFn
	oldBuild, oldLaunch, oldLog, oldSummary := dotnetBuildRunnerFn, dotnetLaunchFn, dotnetLogDirFn, dotnetSummaryFn
	t.Cleanup(func() {
		dotnetStopProcessesFn, listProcessesFn, dotnetParentPIDsFn = oldStop, oldList, oldParents
		dotnetBuildRunnerFn, dotnetLaunchFn, dotnetLogDirFn, dotnetSummaryFn = oldBuild, oldLaunch, oldLog, oldSummary
	})
	ex := &dotnetExecution{crashed: map[string]bool{}, failed: map[string]bool{}}
	dotnetStopProcessesFn = func(pids []int) { ex.trace = append(ex.trace, "stop") }
	listProcessesFn = func() []DetectedProcess { return nil }
	dotnetParentPIDsFn = func() map[int]int { return nil }
	dotnetBuildRunnerFn = func(_ context.Context, d string, _ []string, args ...string) (string, error) {
		if len(args) > 0 && args[0] == "msbuild" {
			return "", nil
		}
		defer func() { writeFakeBuild(d) }()
		ex.trace = append(ex.trace, "build:"+filepath.Base(d))
		return "", nil
	}
	dotnetLogDirFn = func() (string, error) { return "/logs", nil }
	dotnetLaunchFn = func(s DotnetServicePlan, _ []string, _ string) (*ManagedProcess, error) {
		ex.trace = append(ex.trace, "launch:"+s.Name)
		if ex.failed[s.Name] {
			return nil, errors.New("cannot start")
		}
		return &ManagedProcess{Name: s.Name, PID: 100}, nil
	}
	dotnetSummaryFn = func(procs []*ManagedProcess, _ time.Duration) ([]string, []int) {
		ex.trace = append(ex.trace, "summary")
		var names []string
		var pids []int
		for _, p := range procs {
			if !ex.crashed[p.Name] {
				names = append(names, p.Name)
				pids = append(pids, p.PID)
			}
		}
		return names, pids
	}
	return ex
}

func newExecutePlan(t *testing.T, files map[string]string, fake *fakeDotnetInstaller) (*DotnetInstrumentationPlan, string) {
	t.Helper()
	dir := t.TempDir()
	for name, content := range files {
		writeDotNetFile(t, dir, name, content)
	}
	stubDotNet(t, true, runtimes10, nil)
	stubDotnetInstaller(t, fake)
	plainTerminal(t)
	return buildDotnetInstrumentationPlan(dotnetProject(dir), testCollectorEndpoint), dir
}

func TestDotnetPlanExecute_InstallsStopsBuildsThenLaunches(t *testing.T) {
	// Arrange
	ex := stubDotnetExecution(t)
	fake := &fakeDotnetInstaller{result: dotnet.Result{Dir: "/home/u/.opentelemetry/dotnet", Version: "1.20.0"}, trace: &ex.trace}
	plan, _ := newExecutePlan(t, map[string]string{"Api/Api.csproj": dotNetWebNet10, "Web/Web.csproj": dotNetWebNet10}, fake)
	plan.Project.RunningProcessIDs = []int{4242}

	// Act
	var err error
	out := captureAll(t, func() { _, err = plan.Execute() })

	// Assert
	if err != nil {
		t.Fatalf("Execute() error = %v", err)
	}
	got := strings.Join(ex.trace, " ")
	want := "install stop build:Api build:Web launch:Api launch:Web summary"
	if got != want {
		t.Errorf("order = %q, want %q", got, want)
	}
	for _, line := range []string{"1.20.0 installed", "Waiting for traffic"} {
		if !strings.Contains(out, line) {
			t.Errorf("output missing %q:\n%s", line, out)
		}
	}
	for _, gone := range []string{"not available yet", "dt-url.net/otel-dotnet", "Instrument your .NET app"} {
		if strings.Contains(out, gone) {
			t.Errorf("output must not contain %q when everything was launched:\n%s", gone, out)
		}
	}
}

func TestDotnetPlanExecute_InstallFailureStopsNothing(t *testing.T) {
	// Arrange
	ex := stubDotnetExecution(t)
	fake := &fakeDotnetInstaller{installErr: errors.New("no network"), trace: &ex.trace}
	plan, _ := newExecutePlan(t, map[string]string{"Api/Api.csproj": dotNetWebNet10}, fake)
	plan.Project.RunningProcessIDs = []int{4242}

	// Act
	var err error
	captureAll(t, func() { _, err = plan.Execute() })

	// Assert
	if err == nil {
		t.Fatal("Execute() error = nil, want an error")
	}
	if got := strings.Join(ex.trace, " "); got != "install" {
		t.Errorf("order = %q, want only install", got)
	}
}

func TestDotnetPlanExecute_ServicesNotRunningBeforeAreLaunchedToo(t *testing.T) {
	// Arrange
	ex := stubDotnetExecution(t)
	plan, _ := newExecutePlan(t, map[string]string{"Api/Api.csproj": dotNetWebNet10, "Web/Web.csproj": dotNetWebNet10},
		&fakeDotnetInstaller{result: dotnet.Result{Dir: "/d", Version: "1.20.0"}})
	plan.Project.RunningProcessIDs = nil

	// Act
	captureAll(t, func() { _, _ = plan.Execute() })

	// Assert
	got := strings.Join(ex.trace, " ")
	if strings.Contains(got, "stop") || !strings.Contains(got, "launch:Api") || !strings.Contains(got, "launch:Web") {
		t.Errorf("order = %q, want no stop and both services launched", got)
	}
}

func TestDotnetPlanExecute_UnsupportedServiceGetsReasonAndWalkthroughOnce(t *testing.T) {
	// Arrange
	ex := stubDotnetExecution(t)
	plan, _ := newExecutePlan(t, map[string]string{"Api/Api.csproj": dotNetWebNet10, "Legacy/Legacy.csproj": dotNetExe48},
		&fakeDotnetInstaller{result: dotnet.Result{Dir: "/d", Version: "1.20.0"}})

	// Act
	out := captureAll(t, func() { _, _ = plan.Execute() })

	// Assert
	if strings.Contains(strings.Join(ex.trace, " "), "launch:Legacy") {
		t.Errorf("the .NET Framework service must not be launched: %v", ex.trace)
	}
	if !strings.Contains(out, "These services can't be instrumented automatically:") || !strings.Contains(out, "Legacy  .NET Framework, not supported yet") {
		t.Errorf("reason missing:\n%s", out)
	}
	if n := strings.Count(out, "dt-url.net/otel-dotnet"); n != 1 {
		t.Errorf("walkthrough link shown %d times, want once:\n%s", n, out)
	}
	if strings.Contains(out, "Project "+plan.Project.Path+" can't be instrumented automatically") {
		t.Errorf("only part of the project is skipped, so the project must not be called non-instrumentable:\n%s", out)
	}
	if !strings.Contains(out, "For manual instrumentation follow: Instrument your .NET app") || !strings.Contains(out, "set these environment variables for your application") {
		t.Errorf("the manual steps for the skipped service are missing:\n%s", out)
	}
}

func TestDotnetPlanExecute_FollowUp(t *testing.T) {
	dotnetFollowUp := installer.FollowUp{Title: "Finish instrumenting your .NET app", URL: "https://dt-url.net/otel-dotnet"}
	tests := []struct {
		name         string
		files        map[string]string
		installErr   error
		failedLaunch string
		wantFollowUp installer.FollowUp
		wantErr      bool
	}{
		{
			name:  "every service launched",
			files: map[string]string{"Api/Api.csproj": dotNetWebNet10, "Web/Web.csproj": dotNetWebNet10},
		},
		{
			name:         "one service launched, one skipped",
			files:        map[string]string{"Api/Api.csproj": dotNetWebNet10, "Legacy/Legacy.csproj": dotNetExe48},
			wantFollowUp: dotnetFollowUp,
		},
		{
			name:       "install fails",
			files:      map[string]string{"Api/Api.csproj": dotNetWebNet10, "Legacy/Legacy.csproj": dotNetExe48},
			installErr: errors.New("no network"),
			wantErr:    true,
		},
		{
			name:         "no service started",
			files:        map[string]string{"Api/Api.csproj": dotNetWebNet10, "Legacy/Legacy.csproj": dotNetExe48},
			failedLaunch: "Api",
			wantErr:      true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			ex := stubDotnetExecution(t)
			if tt.failedLaunch != "" {
				ex.failed[tt.failedLaunch] = true
			}
			fake := &fakeDotnetInstaller{result: dotnet.Result{Dir: "/d", Version: "1.20.0"}, installErr: tt.installErr}
			plan, _ := newExecutePlan(t, tt.files, fake)

			// Act
			var followUp installer.FollowUp
			var err error
			captureAll(t, func() { followUp, err = plan.Execute() })

			// Assert
			if (err != nil) != tt.wantErr {
				t.Fatalf("Execute() error = %v, wantErr %v", err, tt.wantErr)
			}
			if followUp != tt.wantFollowUp {
				t.Errorf("follow-up = %+v, want %+v", followUp, tt.wantFollowUp)
			}
		})
	}
}

func TestDotnetPlanExecute_SkippedServiceShowsWalkthroughOnceInRunOutput(t *testing.T) {
	// Arrange
	stubDotnetExecution(t)
	plan, _ := newExecutePlan(t, map[string]string{"Api/Api.csproj": dotNetWebNet10, "Legacy/Legacy.csproj": dotNetExe48},
		&fakeDotnetInstaller{result: dotnet.Result{Dir: "/d", Version: "1.20.0"}})

	// Act
	var followUp installer.FollowUp
	out := captureAll(t, func() { followUp, _ = plan.Execute() })

	// Assert
	if n := strings.Count(out, "For manual instrumentation follow:"); n != 1 {
		t.Errorf("\"For manual instrumentation follow:\" shown %d times in the run output, want once:\n%s", n, out)
	}
	if followUp.URL != "https://dt-url.net/otel-dotnet" {
		t.Errorf("follow-up URL = %q, want the .NET walkthrough for the watch footer", followUp.URL)
	}
}

func TestDotnetPlanExecute_ManualPlanReturnsFollowUp(t *testing.T) {
	// Arrange
	ex := stubDotnetExecution(t)
	fake := &fakeDotnetInstaller{}
	plan, _ := newExecutePlan(t, map[string]string{"Legacy/Legacy.csproj": dotNetExe48}, fake)
	want := installer.FollowUp{Title: "Finish instrumenting your .NET app", URL: "https://dt-url.net/otel-dotnet"}

	// Act
	var followUp installer.FollowUp
	var err error
	captureAll(t, func() { followUp, err = plan.Execute() })

	// Assert
	if err != nil {
		t.Fatalf("manual outcome must succeed: %v", err)
	}
	if followUp != want {
		t.Errorf("follow-up = %+v, want %+v", followUp, want)
	}
	if fake.installs != 0 || len(ex.trace) != 0 {
		t.Errorf("a manual plan must install, build and launch nothing: installs=%d trace=%v", fake.installs, ex.trace)
	}
}

func TestDotnetPlanExecute_OneServiceCrashesAtStartupStillSucceeds(t *testing.T) {
	// Arrange
	ex := stubDotnetExecution(t)
	ex.crashed["Api"] = true
	plan, _ := newExecutePlan(t, map[string]string{"Api/Api.csproj": dotNetWebNet10, "Web/Web.csproj": dotNetWebNet10},
		&fakeDotnetInstaller{result: dotnet.Result{Dir: "/d", Version: "1.20.0"}})

	// Act
	var err error
	captureAll(t, func() { _, err = plan.Execute() })

	// Assert
	if err != nil {
		t.Errorf("Execute() error = %v, want success while one service runs", err)
	}
}

func TestDotnetPlanExecute_NoServiceStartedIsAFailure(t *testing.T) {
	// Arrange
	ex := stubDotnetExecution(t)
	ex.failed["Api"] = true
	plan, _ := newExecutePlan(t, map[string]string{"Api/Api.csproj": dotNetWebNet10},
		&fakeDotnetInstaller{result: dotnet.Result{Dir: "/d", Version: "1.20.0"}})

	// Act
	var err error
	out := captureAll(t, func() { _, err = plan.Execute() })

	// Assert
	var ife *installer.InstallFailedError
	if !errors.As(err, &ife) || ife.Step != "dotnet-launch" {
		t.Errorf("Execute() error = %v, want InstallFailedError for dotnet-launch", err)
	}
	if !strings.Contains(out, "No services are running") {
		t.Errorf("output should tell that nothing is running:\n%s", out)
	}
}

func TestDotnetPlanExecute_FailedBuildSkipsThatServiceOnly(t *testing.T) {
	// Arrange
	ex := stubDotnetExecution(t)
	dotnetBuildRunnerFn = func(_ context.Context, d string, _ []string, args ...string) (string, error) {
		if len(args) > 0 && args[0] == "msbuild" {
			return "", nil
		}
		defer func() { writeFakeBuild(d) }()
		ex.trace = append(ex.trace, "build:"+filepath.Base(d))
		if filepath.Base(d) == "Api" {
			return "error CS1002", errors.New("exit status 1")
		}
		return "", nil
	}
	plan, _ := newExecutePlan(t, map[string]string{"Api/Api.csproj": dotNetWebNet10, "Web/Web.csproj": dotNetWebNet10},
		&fakeDotnetInstaller{result: dotnet.Result{Dir: "/d", Version: "1.20.0"}})

	// Act
	var err error
	captureAll(t, func() { _, err = plan.Execute() })

	// Assert
	got := strings.Join(ex.trace, " ")
	if err != nil || strings.Contains(got, "launch:Api") || !strings.Contains(got, "launch:Web") {
		t.Errorf("err = %v, order = %q, want Web launched and Api not", err, got)
	}
}

func TestDotnetPlanExecute_WalkthroughIsAHyperlinkInCapableTerminals(t *testing.T) {
	// Arrange
	dir := t.TempDir()
	writeDotNetFile(t, dir, "Api/Api.csproj", dotNetWebNet10)
	stubDotNet(t, false, "", nil)
	stubDotnetInstaller(t, &fakeDotnetInstaller{})
	t.Setenv("TERM_PROGRAM", "vscode")
	plan := buildDotnetInstrumentationPlan(dotnetProject(dir), testCollectorEndpoint)

	// Act
	out := captureAll(t, func() { _, _ = plan.Execute() })

	// Assert
	if want := "\x1b]8;;https://dt-url.net/otel-dotnet\x1b\\Instrument your .NET app\x1b]8;;\x1b\\"; !strings.Contains(out, want) {
		t.Errorf("the text itself should be the OSC 8 hyperlink:\n%q", out)
	}
	if strings.Contains(out, "→") {
		t.Errorf("no separate address line is needed when the text is a link:\n%q", out)
	}
}

func TestDotnetPlanExecute_ReusedInstallation(t *testing.T) {
	// Arrange
	stubDotnetExecution(t)
	plan, _ := newExecutePlan(t, map[string]string{"Api/Api.csproj": dotNetWebNet10},
		&fakeDotnetInstaller{result: dotnet.Result{Dir: "/d", Version: "1.20.0", Reused: true}})

	// Act
	out := captureAll(t, func() { _, _ = plan.Execute() })

	// Assert
	if !strings.Contains(out, "1.20.0 already installed") {
		t.Errorf("output should say the installation is already installed:\n%s", out)
	}
}

func TestDotnetPlanExecute_FailureNamesTheStage(t *testing.T) {
	// Arrange
	dir := t.TempDir()
	writeDotNetFile(t, dir, "Api/Api.csproj", dotNetWebNet10)
	stubDotNet(t, true, runtimes10, nil)
	cause := &dotnet.InstallError{Stage: dotnet.StageVerification, Err: dotnet.ErrChecksumMismatch}
	stubDotnetInstaller(t, &fakeDotnetInstaller{installErr: cause})
	plan := buildDotnetInstrumentationPlan(dotnetProject(dir), testCollectorEndpoint)

	// Act
	var err error
	captureAll(t, func() { _, err = plan.Execute() })

	// Assert
	var ie *dotnet.InstallError
	if !errors.As(err, &ie) || ie.Stage != dotnet.StageVerification {
		t.Errorf("Execute() error = %v, want the verification-stage InstallError", err)
	}
}

func TestBuildDotnetInstrumentationPlan_InstrumentationLogsGoToAWritableDirectory(t *testing.T) {
	// Arrange
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv(dotnetAutoLogDirVar, "")
	dir := t.TempDir()
	writeDotNetFile(t, dir, "Api/Api.csproj", dotNetWebNet10)
	stubDotNet(t, true, runtimes10, nil)
	stubDotnetInstaller(t, &fakeDotnetInstaller{})

	// Act
	plan := buildDotnetInstrumentationPlan(dotnetProject(dir), testCollectorEndpoint)
	out := helpers.CaptureStdout(t, plan.PrintPlanSteps)

	// Assert
	want := filepath.Join(home, ".opentelemetry", "dotnet-logs", "auto-instrumentation")
	if got := plan.EnvVars[dotnetAutoLogDirVar]; got != want {
		t.Errorf("%s = %q, want %q", dotnetAutoLogDirVar, got, want)
	}
	if !strings.Contains(out, filepath.Join(home, ".opentelemetry", "dotnet-logs")) {
		t.Errorf("preview should show the log directory:\n%s", out)
	}
}

func TestBuildDotnetInstrumentationPlan_UsersLogDirectoryIsKept(t *testing.T) {
	// Arrange
	t.Setenv(dotnetAutoLogDirVar, "/my/logs")
	dir := t.TempDir()
	writeDotNetFile(t, dir, "Api/Api.csproj", dotNetWebNet10)
	stubDotNet(t, true, runtimes10, nil)
	stubDotnetInstaller(t, &fakeDotnetInstaller{})

	// Act
	plan := buildDotnetInstrumentationPlan(dotnetProject(dir), testCollectorEndpoint)

	// Assert
	if _, set := plan.EnvVars[dotnetAutoLogDirVar]; set {
		t.Errorf("the plan must not override the user's %s", dotnetAutoLogDirVar)
	}
}

func TestPrintPlanSteps_NoLaunchNotesWhenNothingIsInstrumented(t *testing.T) {
	// Arrange
	dir := t.TempDir()
	writeDotNetFile(t, dir, "Legacy/Legacy.csproj", dotNetExe48)
	stubDotNet(t, true, runtimes10, nil)
	stubDotnetInstaller(t, &fakeDotnetInstaller{})
	stubLogDir(t)

	// Act
	plan := buildDotnetInstrumentationPlan(dotnetProject(dir), testCollectorEndpoint)
	out := helpers.CaptureStdout(t, plan.PrintPlanSteps)

	// Assert
	for _, unwanted := range []string{"Every service listed above", testLogDir} {
		if strings.Contains(out, unwanted) {
			t.Errorf("preview must not contain %q when no service is launched:\n%s", unwanted, out)
		}
	}
}

func TestBuildDotnetInstrumentationPlan_AspireAppIsManual(t *testing.T) {
	// Arrange
	dir := t.TempDir()
	writeDotNetFile(t, dir, "Api/Api.csproj", dotNetWebNet10)
	writeDotNetFile(t, dir, "AppHost/AppHost.csproj", `<Project Sdk="Microsoft.NET.Sdk"><PropertyGroup><OutputType>Exe</OutputType><TargetFramework>net10.0</TargetFramework></PropertyGroup><ItemGroup><PackageReference Include="Aspire.Hosting.AppHost"/></ItemGroup></Project>`)
	stubDotNet(t, true, runtimes10, nil)
	stubDotnetInstaller(t, &fakeDotnetInstaller{})

	// Act
	plan := buildDotnetInstrumentationPlan(dotnetProject(dir), testCollectorEndpoint)

	// Assert
	if !strings.Contains(plan.ManualReason, "Aspire app") || !strings.Contains(plan.ManualReason, "AppHost") {
		t.Errorf("ManualReason = %q, want the Aspire explanation", plan.ManualReason)
	}
	if plan.anyInstrumented() {
		t.Errorf("no service may be instrumented for an Aspire app: %+v", plan.Services)
	}
	if len(plan.Services) != 1 || !strings.Contains(plan.Services[0].Note, "AppHost") {
		t.Errorf("services = %+v, want Api noted as started by the AppHost", plan.Services)
	}
}
