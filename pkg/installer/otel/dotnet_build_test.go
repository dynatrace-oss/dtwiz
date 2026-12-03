package otel

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/dynatrace-oss/dtwiz/pkg/installer/otel/dotnet"
	"github.com/dynatrace-oss/dtwiz/test/helpers"
)

// planWithTwoServices returns a plan for Api (needs a build) and Web (needs a build).
func planWithTwoServices(t *testing.T) (*DotnetInstrumentationPlan, string) {
	t.Helper()
	dir := t.TempDir()
	writeDotNetFile(t, dir, "Api/Api.csproj", dotNetWebNet10)
	writeDotNetFile(t, dir, "Web/Web.csproj", dotNetWebNet10)
	stubDotNet(t, true, runtimes10, nil)
	stubDotnetInstaller(t, &fakeDotnetInstaller{})
	return buildDotnetInstrumentationPlan(dotnetProject(dir), testCollectorEndpoint), dir
}

func stubDotnetBuildRunner(t *testing.T, run dotnet.BuildRunner) {
	t.Helper()
	old := dotnetBuildRunnerFn
	t.Cleanup(func() { dotnetBuildRunnerFn = old })
	dotnetBuildRunnerFn = run
}

func TestBuildServices_BuildsOnlyServicesThatNeedIt(t *testing.T) {
	// Arrange
	dir := t.TempDir()
	writeDotNetFile(t, dir, "Api/Api.csproj", dotNetWebNet10)
	writeDotNetFile(t, dir, "Web/Web.csproj", dotNetWebNet10)
	old := time.Now().Add(-2 * time.Hour)
	for _, f := range []string{"Api/Api.csproj", "Web/Web.csproj"} {
		_ = os.Chtimes(filepath.Join(dir, filepath.FromSlash(f)), old, old)
	}
	markBuilt(t, dir, old.Add(time.Hour))
	stubDotNet(t, true, runtimes10, nil)
	stubDotnetInstaller(t, &fakeDotnetInstaller{})
	plan := buildDotnetInstrumentationPlan(dotnetProject(dir), testCollectorEndpoint)
	var built []string
	stubDotnetBuildRunner(t, func(_ context.Context, d string, _ []string, args ...string) (string, error) {
		if len(args) > 0 && args[0] == "msbuild" {
			return "", nil
		}
		defer func() { writeFakeBuild(d) }()
		built = append(built, filepath.Base(d))
		return "", nil
	})

	// Act
	var err error
	helpers.CaptureStdout(t, func() { err = plan.buildServices(context.Background()) })

	// Assert
	if err != nil {
		t.Fatalf("buildServices() error = %v", err)
	}
	if len(built) != 1 || built[0] != "Web" {
		t.Errorf("built = %v, want only Web", built)
	}
}

func TestBuildServices_FailureOfOneDoesNotStopTheNext(t *testing.T) {
	// Arrange
	plan, _ := planWithTwoServices(t)
	var order []string
	stubDotnetBuildRunner(t, func(_ context.Context, d string, _ []string, args ...string) (string, error) {
		if len(args) > 0 && args[0] == "msbuild" {
			return "", nil
		}
		defer func() { writeFakeBuild(d) }()
		order = append(order, filepath.Base(d))
		if filepath.Base(d) == "Api" {
			return "error CS1002: ; expected", errors.New("exit status 1")
		}
		return "", nil
	})

	// Act
	var err error
	out := helpers.CaptureStdout(t, func() { err = plan.buildServices(context.Background()) })

	// Assert
	if err != nil {
		t.Fatalf("buildServices() error = %v", err)
	}
	if strings.Join(order, ",") != "Api,Web" {
		t.Errorf("build order = %v, want Api then Web", order)
	}
	byName := map[string]DotnetServicePlan{}
	for _, s := range plan.Services {
		byName[s.Name] = s
	}
	if !byName["Api"].BuildFailed || byName["Web"].BuildFailed {
		t.Errorf("BuildFailed: Api=%v Web=%v, want true and false", byName["Api"].BuildFailed, byName["Web"].BuildFailed)
	}
	for _, want := range []string{"Build of Api failed", "CS1002", "Api is not launched"} {
		if !strings.Contains(out, want) {
			t.Errorf("output missing %q:\n%s", want, out)
		}
	}
}

func TestBuildServices_SuccessUpdatesLibraryAndLaunchCommand(t *testing.T) {
	// Arrange
	plan, dir := planWithTwoServices(t)
	stubDotnetBuildRunner(t, func(_ context.Context, d string, _ []string, args ...string) (string, error) {
		if len(args) > 0 && args[0] == "msbuild" {
			return "", nil
		}
		defer func() { writeFakeBuild(d) }()
		name := filepath.Base(d)
		writeDotNetFile(t, dir, name+"/bin/Debug/net10.0/"+name+".dll", "")
		writeDotNetFile(t, dir, name+"/bin/Debug/net10.0/"+name+".runtimeconfig.json", "{}")
		return "", nil
	})

	// Act
	helpers.CaptureStdout(t, func() { _ = plan.buildServices(context.Background()) })

	// Assert
	for _, s := range plan.Services {
		if !s.Build.Existing || s.BuildFailed {
			t.Errorf("%s: build info = %+v failed=%v, want an existing build", s.Name, s.Build, s.BuildFailed)
		}
		if !strings.Contains(s.LaunchCommand, filepath.Join("bin", "Debug", "net10.0", s.Name+".dll")) {
			t.Errorf("%s: launch command = %q", s.Name, s.LaunchCommand)
		}
	}
}

func TestBuildServices_InterruptedStopsTheBuilds(t *testing.T) {
	// Arrange
	plan, _ := planWithTwoServices(t)
	ctx, cancel := context.WithCancel(context.Background())
	calls := 0
	stubDotnetBuildRunner(t, func(ctx context.Context, _ string, _ []string, args ...string) (string, error) {
		if len(args) > 0 && args[0] == "msbuild" {
			return "", nil
		}
		calls++
		cancel()
		return "", ctx.Err()
	})

	// Act
	var err error
	helpers.CaptureStdout(t, func() { err = plan.buildServices(ctx) })

	// Assert
	if !errors.Is(err, context.Canceled) {
		t.Errorf("buildServices() error = %v, want context.Canceled", err)
	}
	if calls != 1 {
		t.Errorf("builds started = %d, want 1", calls)
	}
	for _, s := range plan.Services {
		if s.BuildFailed {
			t.Errorf("%s marked failed by an interruption", s.Name)
		}
	}
}

// writeFakeBuild writes the library and runtime configuration a successful
// build of the service in dir leaves behind.
func writeFakeBuild(dir string) {
	name := filepath.Base(dir)
	if projects, _ := filepath.Glob(filepath.Join(dir, "*.csproj")); len(projects) == 1 {
		name = strings.TrimSuffix(filepath.Base(projects[0]), ".csproj")
	}
	out := filepath.Join(dir, "bin", "Debug", "net10.0")
	_ = os.MkdirAll(out, 0o755)
	_ = os.WriteFile(filepath.Join(out, name+".dll"), nil, 0o644)
	_ = os.WriteFile(filepath.Join(out, name+".runtimeconfig.json"), []byte("{}"), 0o644)
}
