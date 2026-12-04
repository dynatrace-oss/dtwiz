//go:build integration

package e2e_test

import (
	"errors"
	"fmt"
	"io/fs"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/dynatrace-oss/dtwiz/pkg/featureflags"
	"github.com/dynatrace-oss/dtwiz/pkg/installer/otel"
	"github.com/dynatrace-oss/dtwiz/test/integration"
	"github.com/dynatrace-oss/dtwiz/test/integration/grail"
)

// dotnetE2E is a .NET fixture project that dtwiz has instrumented and started.
type dotnetE2E struct {
	env     *integration.TestEnv
	svcName string
	appDir  string
	port    int
	home    string // isolated home directory holding every dtwiz artifact
}

// setupDotnetE2E copies the dotnet-http fixture, points the process at an
// isolated home directory and runs the real `install otel` path against the
// fixture: collector, .NET instrumentation, build and launch.
//
// The home directory is isolated because uninstall deletes ~/.opentelemetry
// content and stops processes; the developer's real instrumentation and
// launch record must survive the test. The tests that use this helper are not
// parallel (t.Setenv forbids it), and so run before parallel tests resume.
func setupDotnetE2E(t *testing.T, lang string, port int) *dotnetE2E {
	t.Helper()
	sdkMajor := requireDotnet10SDK(t)

	env := integration.SetupIntegration(t)
	svcName := integration.ServiceName(env, lang)

	appDir := integration.PrepareFixture(t, env, "dotnet-http", svcName)
	// The service name is the project name; a per-run name keeps traces of
	// earlier runs from satisfying the Grail query.
	if err := os.Rename(filepath.Join(appDir, "dotnet-http.csproj"), filepath.Join(appDir, svcName+".csproj")); err != nil {
		t.Fatalf("rename fixture project: %v", err)
	}

	// The fixture targets net10.0, but a machine with only a newer runtime
	// (for example .NET 11) cannot run that build. Target the newest installed
	// SDK's major version instead.
	csproj := filepath.Join(appDir, svcName+".csproj")
	content, err := os.ReadFile(csproj)
	if err != nil {
		t.Fatalf("read fixture project: %v", err)
	}
	retargeted := strings.Replace(string(content), "<TargetFramework>net10.0</TargetFramework>",
		fmt.Sprintf("<TargetFramework>net%d.0</TargetFramework>", sdkMajor), 1)
	if err := os.WriteFile(csproj, []byte(retargeted), 0o644); err != nil {
		t.Fatalf("write fixture project: %v", err)
	}

	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home) // Windows
	t.Setenv("TEST_DOTNET_APP_PORT", strconv.Itoa(port))
	// A build server or MSBuild node left over from an earlier build keeps the
	// HOME it started with. Once that temp directory is gone, NuGet restore
	// fails with "RestoreTask returned false but did not log an error".
	t.Setenv("MSBUILDDISABLENODEREUSE", "1")
	t.Setenv("DOTNET_CLI_USE_MSBUILD_SERVER", "0")
	t.Setenv("DOTNET_SKIP_FIRST_TIME_EXPERIENCE", "1")
	t.Setenv("DOTNET_NOLOGO", "1")
	// MSBuild turns every environment variable into a property. The makefile
	// exports VERSION=dev, which becomes the package Version and makes NuGet
	// restore fail silently. t.Setenv registers the restore of the original
	// value; the Unsetenv then removes the variable for the test.
	t.Setenv("VERSION", "")
	_ = os.Unsetenv("VERSION")
	featureflags.SetCLIOverrideForTest(t, featureflags.DotNetOtel, true)

	integration.RegisterPortCleanup(t, port)
	t.Cleanup(func() {
		// Best effort: stops the collector and whatever launch left behind.
		if err := otel.UninstallOtelCollector(env.EnvURL, env.PlatformToken, false); err != nil {
			t.Logf("warning: UninstallOtelCollector: %v", err)
		}
	})

	t.Logf("installing OTel Collector and .NET instrumentation (service: %s)", svcName)
	if _, err := otel.InstallOtelCollectorWithProject(env.EnvURL, env.ClassicToken, env.PlatformToken, appDir, false); err != nil {
		t.Fatalf("InstallOtelCollectorWithProject: %v", err)
	}
	return &dotnetE2E{env: env, svcName: svcName, appDir: appDir, port: port, home: home}
}

// TestOTelDotnetAutoInstrumentation installs the OTel Collector and the
// OpenTelemetry .NET auto-instrumentation for a plain ASP.NET Core app, sends
// a request to the launched service and waits for its trace in Grail.
//
// Not marked parallel: it installs the collector on its default ports.
//
// Required env vars: TEST_DT_ENVIRONMENT, TEST_DT_PLATFORM_TOKEN.
// Requires: dotnet 10 SDK or newer on PATH and network access for the download.
func TestOTelDotnetAutoInstrumentation(t *testing.T) {
	// Arrange
	app := setupDotnetE2E(t, "dotnet", 18083)

	// Act
	integration.WaitForPort(t, app.port, 30*time.Second)
	integration.TriggerRequestOnPort(t, app.port)

	// Assert
	t.Logf("waiting for traces in Grail (service: %q)", app.svcName)
	traces := grail.RequireTraces(t, app.env.Client, app.svcName,
		grail.WithTimeout(180*time.Second),
		grail.WithInterval(20*time.Second),
	)
	t.Logf("found %d trace(s) for service %q", len(traces), app.svcName)
}

// TestOTelDotnetUninstall installs the .NET instrumentation, then runs
// `uninstall otel` and checks that it stops the launched service, removes the
// instrumentation, logs and launch record, leaves the project directory as
// it was, and has nothing left to do on a second run.
//
// Not marked parallel (see setupDotnetE2E).
//
// Required env vars: TEST_DT_ENVIRONMENT, TEST_DT_PLATFORM_TOKEN.
// Requires: dotnet 10 SDK or newer on PATH and network access for the download.
func TestOTelDotnetUninstall(t *testing.T) {
	// Arrange
	app := setupDotnetE2E(t, "dotnet-uninstall", 18084)
	integration.WaitForPort(t, app.port, 30*time.Second)

	artifacts := []string{
		filepath.Join(app.home, ".opentelemetry", "dotnet"),
		filepath.Join(app.home, ".opentelemetry", "dotnet-logs"),
		filepath.Join(app.home, ".opentelemetry", "dtwiz", "dotnet-services.json"),
	}
	for _, p := range artifacts {
		if _, err := os.Stat(p); err != nil {
			t.Fatalf("expected %s after install: %v", p, err)
		}
	}
	projectBefore := listTree(t, app.appDir)

	// Act
	err := otel.UninstallOtelCollector(app.env.EnvURL, app.env.PlatformToken, false)
	secondErr := otel.UninstallOtelCollector(app.env.EnvURL, app.env.PlatformToken, false)

	// Assert
	if err != nil {
		t.Fatalf("UninstallOtelCollector: %v", err)
	}
	if !portClosesWithin(app.port, 15*time.Second) {
		t.Errorf("service on port %d is still running after uninstall", app.port)
	}
	for _, p := range artifacts {
		if _, err := os.Stat(p); !errors.Is(err, fs.ErrNotExist) {
			t.Errorf("%s still exists after uninstall (stat error: %v)", p, err)
		}
	}
	if after := listTree(t, app.appDir); !equalStrings(projectBefore, after) {
		t.Errorf("project directory changed by uninstall\nbefore: %v\nafter:  %v", projectBefore, after)
	}
	if secondErr != nil {
		t.Errorf("second UninstallOtelCollector: %v", secondErr)
	}
}

// requireDotnet10SDK skips the test unless a .NET 10 or newer SDK is
// installed: the OpenTelemetry .NET instrumentation, and so dtwiz, supports
// only applications targeting .NET 10 or newer. It returns the newest
// installed SDK major version.
func requireDotnet10SDK(t *testing.T) int {
	t.Helper()
	out, err := exec.Command("dotnet", "--list-sdks").Output()
	if err != nil {
		t.Skipf("dotnet not usable: %v", err)
	}
	newest := 0
	for _, line := range strings.Split(string(out), "\n") {
		major, _, _ := strings.Cut(strings.TrimSpace(line), ".")
		if n, err := strconv.Atoi(major); err == nil && n > newest {
			newest = n
		}
	}
	if newest < 10 {
		t.Skip(".NET 10 SDK or newer not found")
	}
	return newest
}

// listTree returns the sorted relative paths of everything below dir.
func listTree(t *testing.T, dir string) []string {
	t.Helper()
	var paths []string
	err := filepath.WalkDir(dir, func(p string, _ fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(dir, p)
		if err != nil {
			return err
		}
		paths = append(paths, rel)
		return nil
	})
	if err != nil {
		t.Fatalf("list %s: %v", dir, err)
	}
	sort.Strings(paths)
	return paths
}

func equalStrings(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// portClosesWithin polls until nothing accepts connections on port.
func portClosesWithin(port int, timeout time.Duration) bool {
	addr := net.JoinHostPort("127.0.0.1", strconv.Itoa(port))
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		conn, err := net.DialTimeout("tcp", addr, time.Second)
		if err != nil {
			return true
		}
		conn.Close()
		time.Sleep(300 * time.Millisecond)
	}
	return false
}
