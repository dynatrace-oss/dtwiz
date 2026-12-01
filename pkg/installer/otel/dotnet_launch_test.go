package otel

import (
	"errors"
	"path/filepath"
	"strings"
	"testing"

	"github.com/dynatrace-oss/dtwiz/pkg/installer/otel/dotnet"
	"github.com/dynatrace-oss/dtwiz/test/helpers"
)

type launched struct {
	service string
	env     []string
	logDir  string
}

func stubDotnetLaunch(t *testing.T, fn func(s DotnetServicePlan, env []string, logDir string) (*ManagedProcess, error)) {
	t.Helper()
	oldLaunch, oldLog := dotnetLaunchFn, dotnetLogDirFn
	t.Cleanup(func() { dotnetLaunchFn, dotnetLogDirFn = oldLaunch, oldLog })
	dotnetLaunchFn = fn
	dotnetLogDirFn = func() (string, error) { return "/home/u/.opentelemetry/dotnet-logs", nil }
}

func twoServicePlan(t *testing.T) *DotnetInstrumentationPlan {
	t.Helper()
	plan, _ := planWithTwoServices(t)
	plan.EnvVars = map[string]string{"CORECLR_ENABLE_PROFILING": "1"}
	return plan
}

func TestLaunchServices_LaunchesEveryInstrumentedServiceEvenIfNotRunning(t *testing.T) {
	// Arrange
	plan := twoServicePlan(t)
	plan.Project.RunningProcessIDs = nil
	var calls []launched
	stubDotnetLaunch(t, func(s DotnetServicePlan, env []string, logDir string) (*ManagedProcess, error) {
		calls = append(calls, launched{s.Name, env, logDir})
		return &ManagedProcess{Name: s.Name, PID: 100 + len(calls)}, nil
	})

	// Act
	var procs []*ManagedProcess
	var failed []string
	helpers.CaptureStdout(t, func() { procs, failed = plan.launchServices() })

	// Assert
	if len(procs) != 2 || len(failed) != 0 {
		t.Fatalf("procs = %d, failed = %v, want 2 and none", len(procs), failed)
	}
	if calls[0].service != "Api" || calls[1].service != "Web" {
		t.Errorf("launched %v, want Api then Web", calls)
	}
	if !strings.Contains(strings.Join(calls[0].env, "\n"), "OTEL_SERVICE_NAME=Api") ||
		!strings.Contains(strings.Join(calls[1].env, "\n"), "OTEL_SERVICE_NAME=Web") {
		t.Errorf("service names missing from the environments")
	}
}

func TestLaunchServices_SkipsUnsupportedAndFailedBuilds(t *testing.T) {
	// Arrange
	plan := twoServicePlan(t)
	plan.Services = append(plan.Services, DotnetServicePlan{Service: dotnet.Service{Name: "Legacy"}, Instrumented: false, Note: ".NET Framework"})
	plan.Services[0].BuildFailed = true
	var names []string
	stubDotnetLaunch(t, func(s DotnetServicePlan, _ []string, _ string) (*ManagedProcess, error) {
		names = append(names, s.Name)
		return &ManagedProcess{Name: s.Name}, nil
	})

	// Act
	helpers.CaptureStdout(t, func() { plan.launchServices() })

	// Assert
	if strings.Join(names, ",") != "Web" {
		t.Errorf("launched %v, want only Web", names)
	}
}

func TestLaunchServices_StartErrorDoesNotStopOthers(t *testing.T) {
	// Arrange
	plan := twoServicePlan(t)
	stubDotnetLaunch(t, func(s DotnetServicePlan, _ []string, _ string) (*ManagedProcess, error) {
		if s.Name == "Api" {
			return nil, errors.New("dotnet not found")
		}
		return &ManagedProcess{Name: s.Name}, nil
	})

	// Act
	var procs []*ManagedProcess
	var failed []string
	out := helpers.CaptureStdout(t, func() { procs, failed = plan.launchServices() })

	// Assert
	if len(procs) != 1 || len(failed) != 1 || failed[0] != "Api" {
		t.Errorf("procs = %d, failed = %v, want 1 and [Api]", len(procs), failed)
	}
	if !strings.Contains(out, "Failed to start Api: dotnet not found") {
		t.Errorf("failure not reported:\n%s", out)
	}
}

func TestDotnetLaunchCmd_UsesLibraryServiceDirectoryAndEnvironment(t *testing.T) {
	// Arrange
	dir := filepath.Join(t.TempDir(), "my projects", "Order")
	lib := filepath.Join(dir, "bin", "Debug", "net10.0", "Order.dll")
	s := DotnetServicePlan{Service: dotnet.Service{Name: "Order", Dir: dir}, Build: dotnet.BuildInfo{Library: lib, Existing: true}}
	env := []string{"A=1"}

	// Act
	cmd, err := dotnetLaunchCmd(s, env)

	// Assert
	if err != nil {
		t.Fatalf("dotnetLaunchCmd() error = %v", err)
	}
	if len(cmd.Args) != 2 || cmd.Args[0] != "dotnet" || cmd.Args[1] != lib {
		t.Errorf("args = %v, want [dotnet %s]", cmd.Args, lib)
	}
	if cmd.Dir != dir {
		t.Errorf("working directory = %q, want the service directory %q", cmd.Dir, dir)
	}
	if len(cmd.Env) != 1 || cmd.Env[0] != "A=1" {
		t.Errorf("env = %v, want exactly the given environment", cmd.Env)
	}
}

func TestDotnetLaunchCmd_UnknownLibraryIsAnError(t *testing.T) {
	// Arrange
	s := DotnetServicePlan{Service: dotnet.Service{Name: "Order"}}

	// Act
	_, err := dotnetLaunchCmd(s, nil)

	// Assert
	if err == nil {
		t.Error("dotnetLaunchCmd() error = nil, want an error for an unknown library")
	}
}
