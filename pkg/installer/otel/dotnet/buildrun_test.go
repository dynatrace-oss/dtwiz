package dotnet_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/dynatrace-oss/dtwiz/pkg/installer/otel/dotnet"
)

func buildService(t *testing.T) dotnet.Service {
	t.Helper()
	dir := t.TempDir()
	return dotnet.Service{
		Name: "Order", AssemblyName: "Order", Dir: dir,
		ProjectFile: filepath.Join(dir, "Order.csproj"), Frameworks: []string{"net8.0"},
	}
}

func TestBuild_SuccessReturnsBuiltLibrary(t *testing.T) {
	// Arrange
	s := buildService(t)
	lib := writeFile(t, s.Dir, "bin/Debug/net8.0/Order.dll", "")
	writeFile(t, s.Dir, "bin/Debug/net8.0/Order.runtimeconfig.json", "{}")
	var gotDir string
	var gotArgs []string
	run := func(_ context.Context, dir string, _ []string, args ...string) (string, error) {
		if gotArgs == nil {
			gotDir, gotArgs = dir, args
		}
		return "ok", nil
	}

	// Act
	got, err := dotnet.Build(context.Background(), run, s, nil)

	// Assert
	if err != nil {
		t.Fatalf("Build() error = %v", err)
	}
	if got != lib {
		t.Errorf("library = %q, want %q", got, lib)
	}
	if gotDir != s.Dir {
		t.Errorf("run dir = %q, want %q", gotDir, s.Dir)
	}
	if len(gotArgs) < 2 || gotArgs[0] != "build" || gotArgs[1] != s.ProjectFile {
		t.Errorf("args = %v, want build <project file> ...", gotArgs)
	}
}

func TestBuild_FailureKeepsOutputTail(t *testing.T) {
	// Arrange
	s := buildService(t)
	var out strings.Builder
	for i := 0; i < 40; i++ {
		out.WriteString("line\n")
	}
	out.WriteString("error CS1002: ; expected\n")
	run := func(context.Context, string, []string, ...string) (string, error) {
		return out.String(), errors.New("exit status 1")
	}

	// Act
	_, err := dotnet.Build(context.Background(), run, s, nil)

	// Assert
	var be *dotnet.BuildError
	if !errors.As(err, &be) {
		t.Fatalf("error = %v, want *BuildError", err)
	}
	if be.Service != "Order" || !strings.Contains(be.Output, "CS1002") {
		t.Errorf("BuildError = %+v, want service Order and the error line", be)
	}
	if got := strings.Count(be.Output, "\n") + 1; got > 20 {
		t.Errorf("output has %d lines, want at most 20", got)
	}
}

func TestBuild_ActivationVariablesNotPassed(t *testing.T) {
	// Arrange
	s := buildService(t)
	env := []string{
		"PATH=/bin", "CORECLR_ENABLE_PROFILING=1", "CORECLR_PROFILER_PATH_64=/x",
		"DOTNET_STARTUP_HOOKS=/hook.dll", "OTEL_DOTNET_AUTO_HOME=/home", "HOME=/h",
	}
	var got []string
	run := func(_ context.Context, _ string, e []string, _ ...string) (string, error) {
		got = e
		return "", nil
	}

	// Act
	_, _ = dotnet.Build(context.Background(), run, s, env)

	// Assert
	want := []string{"PATH=/bin", "HOME=/h"}
	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Errorf("env = %v, want %v", got, want)
	}
}

func TestBuild_CancelledContextReturnsPromptly(t *testing.T) {
	// Arrange
	s := buildService(t)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	run := func(ctx context.Context, _ string, _ []string, _ ...string) (string, error) {
		<-ctx.Done()
		return "", ctx.Err()
	}

	// Act
	_, err := dotnet.Build(ctx, run, s, nil)

	// Assert
	if !errors.Is(err, context.Canceled) {
		t.Errorf("error = %v, want context.Canceled", err)
	}
}

func TestBuild_NoLibraryProducedFails(t *testing.T) {
	// Arrange
	s := buildService(t)
	run := func(context.Context, string, []string, ...string) (string, error) { return "", nil }

	// Act
	got, err := dotnet.Build(context.Background(), run, s, nil)

	// Assert
	var be *dotnet.BuildError
	if !errors.As(err, &be) || got != "" {
		t.Errorf("Build() = %q, %v, want a *BuildError and no library", got, err)
	}
}

func TestBuild_UsesMSBuildTargetPath(t *testing.T) {
	// Arrange
	s := buildService(t)
	lib := writeFile(t, t.TempDir(), "custom/Order.dll", "")
	run := func(_ context.Context, _ string, _ []string, args ...string) (string, error) {
		if args[0] == "msbuild" {
			return lib + "\n", nil
		}
		return "ok", nil
	}

	// Act
	got, err := dotnet.Build(context.Background(), run, s, nil)

	// Assert
	if err != nil || got != lib {
		t.Errorf("Build() = %q, %v, want %q", got, err, lib)
	}
}

func TestBuild_FindsArtifactsOutput(t *testing.T) {
	// Arrange
	root := t.TempDir()
	dir := filepath.Join(root, "src", "Order")
	s := dotnet.Service{Name: "Order", AssemblyName: "Order", Dir: dir,
		ProjectFile: filepath.Join(dir, "Order.csproj"), Frameworks: []string{"net8.0"}}
	lib := writeFile(t, root, "artifacts/bin/Order/debug/Order.dll", "")
	writeFile(t, root, "artifacts/bin/Order/debug/Order.runtimeconfig.json", "{}")
	run := func(context.Context, string, []string, ...string) (string, error) { return "", nil }

	// Act
	got, err := dotnet.Build(context.Background(), run, s, nil)

	// Assert
	if err != nil || got != lib {
		t.Errorf("Build() = %q, %v, want %q", got, err, lib)
	}
}

func multiTargetService(t *testing.T) dotnet.Service {
	t.Helper()
	s := buildService(t)
	s.Frameworks = []string{"net8.0", "net10.0"}
	s.TargetFramework = "net10.0"
	return s
}

func TestBuild_MultiTargetBuildsAndAsksForTheTargetFramework(t *testing.T) {
	// Arrange
	s := multiTargetService(t)
	lib := writeFile(t, t.TempDir(), "custom/Order.dll", "")
	var buildArgs, msbuildArgs []string
	run := func(_ context.Context, _ string, _ []string, args ...string) (string, error) {
		if args[0] == "msbuild" {
			msbuildArgs = args
			return lib + "\n", nil
		}
		buildArgs = args
		return "ok", nil
	}

	// Act
	_, err := dotnet.Build(context.Background(), run, s, nil)

	// Assert
	if err != nil {
		t.Fatalf("Build() error = %v", err)
	}
	if got := strings.Join(buildArgs, " "); !strings.Contains(got, "-f net10.0") {
		t.Errorf("build args = %q, want -f net10.0", got)
	}
	if got := strings.Join(msbuildArgs, " "); !strings.Contains(got, "-p:TargetFramework=net10.0") {
		t.Errorf("msbuild args = %q, want -p:TargetFramework=net10.0", got)
	}
}

func TestBuild_MultiTargetIgnoresNewerLibraryOfOtherFramework(t *testing.T) {
	// Arrange
	s := multiTargetService(t)
	want := writeFile(t, s.Dir, "bin/Debug/net10.0/Order.dll", "")
	writeFile(t, s.Dir, "bin/Debug/net10.0/Order.runtimeconfig.json", "{}")
	writeFile(t, s.Dir, "bin/Debug/net8.0/Order.dll", "")
	writeFile(t, s.Dir, "bin/Debug/net8.0/Order.runtimeconfig.json", "{}")
	okRun := func(_ context.Context, _ string, _ []string, args ...string) (string, error) {
		if args[0] == "msbuild" {
			return "", errors.New("msbuild unavailable")
		}
		return "ok", nil
	}

	// Act
	got, err := dotnet.Build(context.Background(), okRun, s, nil)

	// Assert
	if err != nil || got != want {
		t.Errorf("Build() = %q, %v, want %q", got, err, want)
	}
}

func TestBuild_MultiTargetArtifactsOutputMatchesTargetFramework(t *testing.T) {
	// Arrange
	root := t.TempDir()
	dir := filepath.Join(root, "src", "Order")
	s := dotnet.Service{Name: "Order", AssemblyName: "Order", Dir: dir,
		ProjectFile: filepath.Join(dir, "Order.csproj"),
		Frameworks:  []string{"net8.0", "net10.0"}, TargetFramework: "net10.0"}
	writeFile(t, root, "artifacts/bin/Order/debug_net8.0/Order.dll", "")
	writeFile(t, root, "artifacts/bin/Order/debug_net8.0/Order.runtimeconfig.json", "{}")
	want := writeFile(t, root, "artifacts/bin/Order/debug_net10.0/Order.dll", "")
	writeFile(t, root, "artifacts/bin/Order/debug_net10.0/Order.runtimeconfig.json", "{}")
	// The net8 build is the newer one.
	later := time.Now().Add(time.Hour)
	if err := os.Chtimes(filepath.Join(root, "artifacts/bin/Order/debug_net8.0/Order.dll"), later, later); err != nil {
		t.Fatal(err)
	}
	run := func(_ context.Context, _ string, _ []string, args ...string) (string, error) {
		if args[0] == "msbuild" {
			return "", errors.New("msbuild unavailable")
		}
		return "ok", nil
	}

	// Act
	got, err := dotnet.Build(context.Background(), run, s, nil)

	// Assert
	if err != nil || got != want {
		t.Errorf("Build() = %q, %v, want %q", got, err, want)
	}
}
