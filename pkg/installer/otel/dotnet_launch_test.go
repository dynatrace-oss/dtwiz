package otel

import (
	"errors"
	"path/filepath"
	"strings"
	"testing"
	"time"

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
	oldRecord, oldStart := dotnetRecordPathFn, dotnetStartTimeFn
	t.Cleanup(func() {
		dotnetLaunchFn, dotnetLogDirFn = oldLaunch, oldLog
		dotnetRecordPathFn, dotnetStartTimeFn = oldRecord, oldStart
	})
	recordPath := filepath.Join(t.TempDir(), "dotnet-services.json")
	dotnetRecordPathFn = func() (string, error) { return recordPath, nil }
	dotnetStartTimeFn = func(pid int) (time.Time, error) { return time.Date(2026, 12, 3, 10, 0, 0, 0, time.UTC), nil }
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

func stubDotnetPorts(t *testing.T, taken map[int]bool, free ...int) {
	t.Helper()
	oldFree, oldPick := dotnetPortFreeFn, dotnetFreePortFn
	t.Cleanup(func() { dotnetPortFreeFn, dotnetFreePortFn = oldFree, oldPick })
	dotnetPortFreeFn = func(port int) bool { return !taken[port] }
	dotnetFreePortFn = func() (int, error) {
		port := free[0]
		free = free[1:]
		return port, nil
	}
}

func envValue(env []string, key string) string {
	for _, kv := range env {
		if k, v, _ := strings.Cut(kv, "="); k == key {
			return v
		}
	}
	return ""
}

func serviceWithProfile(t *testing.T, name, url string) DotnetServicePlan {
	t.Helper()
	dir := t.TempDir()
	if url != "" {
		writeDotNetFile(t, dir, "Properties/launchSettings.json", `{"profiles":{"http":{"commandName":"Project","applicationUrl":"`+url+`"}}}`)
	}
	return DotnetServicePlan{Service: dotnet.Service{Name: name, Dir: dir}}
}

func TestWithListenURL_UsesLaunchProfileAddress(t *testing.T) {
	// Arrange
	stubDotnetPorts(t, nil)
	s := serviceWithProfile(t, "Basket", "http://localhost:5221")

	// Act
	env := withListenURL(nil, s, map[int]bool{})

	// Assert
	if got := envValue(env, "ASPNETCORE_URLS"); got != "http://localhost:5221" {
		t.Errorf("ASPNETCORE_URLS = %q, want http://localhost:5221", got)
	}
}

func TestWithListenURL_TwoServicesWithTheSamePortGetDifferentOnes(t *testing.T) {
	// Arrange
	stubDotnetPorts(t, nil, 45001)
	a := serviceWithProfile(t, "A", "http://localhost:5000")
	b := serviceWithProfile(t, "B", "http://localhost:5000")
	used := map[int]bool{}

	// Act
	var out string
	envA := withListenURL(nil, a, used)
	helpers.CaptureStdout(t, func() { out = envValue(withListenURL(nil, b, used), "ASPNETCORE_URLS") })

	// Assert
	if got := envValue(envA, "ASPNETCORE_URLS"); got != "http://localhost:5000" {
		t.Errorf("A = %q, want its profile address", got)
	}
	if out != "http://localhost:45001" {
		t.Errorf("B = %q, want http://localhost:45001", out)
	}
}

func TestWithListenURL_PortInUseAndNoProfileGetFreePort(t *testing.T) {
	// Arrange
	stubDotnetPorts(t, map[int]bool{5221: true}, 45002, 45003)
	busy := serviceWithProfile(t, "Busy", "http://localhost:5221")
	none := serviceWithProfile(t, "None", "")
	used := map[int]bool{}

	// Act
	var busyURL string
	helpers.CaptureStdout(t, func() { busyURL = envValue(withListenURL(nil, busy, used), "ASPNETCORE_URLS") })
	noneURL := envValue(withListenURL(nil, none, used), "ASPNETCORE_URLS")

	// Assert
	if busyURL != "http://localhost:45002" || noneURL != "http://localhost:45003" {
		t.Errorf("busy = %q, none = %q, want free ports 45002 and 45003", busyURL, noneURL)
	}
}

func TestWithListenURL_KeepsUserSetting(t *testing.T) {
	// Arrange
	stubDotnetPorts(t, nil)
	s := serviceWithProfile(t, "Basket", "http://localhost:5221")
	env := []string{"ASPNETCORE_URLS=http://0.0.0.0:9000"}

	// Act
	got := withListenURL(env, s, map[int]bool{})

	// Assert
	if len(got) != 1 || got[0] != env[0] {
		t.Errorf("env = %v, want it unchanged", got)
	}
}

func TestLaunchServices_InheritedListenVariablesIgnoredForSeveralServices(t *testing.T) {
	// Arrange
	t.Setenv("ASPNETCORE_URLS", "http://0.0.0.0:9000")
	stubDotnetPorts(t, nil, 45010, 45011)
	plan := twoServicePlan(t)
	var envs [][]string
	stubDotnetLaunch(t, func(s DotnetServicePlan, env []string, _ string) (*ManagedProcess, error) {
		envs = append(envs, env)
		return &ManagedProcess{Name: s.Name}, nil
	})

	// Act
	helpers.CaptureStdout(t, func() { plan.launchServices() })

	// Assert
	if len(envs) != 2 {
		t.Fatalf("launched %d services, want 2", len(envs))
	}
	a, b := envValue(envs[0], "ASPNETCORE_URLS"), envValue(envs[1], "ASPNETCORE_URLS")
	if a == "" || a == "http://0.0.0.0:9000" || a == b {
		t.Errorf("ASPNETCORE_URLS = %q and %q, want two distinct addresses of their own", a, b)
	}
}

func TestLaunchServices_InheritedListenVariableKeptForSingleService(t *testing.T) {
	// Arrange
	t.Setenv("ASPNETCORE_URLS", "http://0.0.0.0:9000")
	stubDotnetPorts(t, nil)
	plan := twoServicePlan(t)
	plan.Services[0].BuildFailed = true
	var got string
	stubDotnetLaunch(t, func(s DotnetServicePlan, env []string, _ string) (*ManagedProcess, error) {
		got = envValue(env, "ASPNETCORE_URLS")
		return &ManagedProcess{Name: s.Name}, nil
	})

	// Act
	helpers.CaptureStdout(t, func() { plan.launchServices() })

	// Assert
	if got != "http://0.0.0.0:9000" {
		t.Errorf("ASPNETCORE_URLS = %q, want the user's value", got)
	}
}

func TestLaunchServices_RecordsStartedServices(t *testing.T) {
	// Arrange
	plan := twoServicePlan(t)
	stubDotnetLaunch(t, func(s DotnetServicePlan, env []string, logDir string) (*ManagedProcess, error) {
		if s.Name == plan.Services[1].Name {
			return nil, errors.New("exited at start-up")
		}
		return &ManagedProcess{Name: s.Name, PID: 4242}, nil
	})

	// Act
	helpers.CaptureStdout(t, func() { plan.launchServices() })

	// Assert
	path, _ := dotnetRecordPathFn()
	records, err := dotnet.ReadRecords(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(records) != 1 || records[0].Name != plan.Services[0].Name || records[0].PID != 4242 || records[0].Started.IsZero() {
		t.Errorf("expected only the started service to be recorded with PID and start time, got %+v", records)
	}
}

func TestLaunchServices_RecordFailureDoesNotFailLaunch(t *testing.T) {
	// Arrange
	plan := twoServicePlan(t)
	stubDotnetLaunch(t, func(s DotnetServicePlan, env []string, logDir string) (*ManagedProcess, error) {
		return &ManagedProcess{Name: s.Name, PID: 7}, nil
	})
	dotnetRecordPathFn = func() (string, error) { return "", errors.New("no home directory") }

	// Act
	var procs []*ManagedProcess
	var failed []string
	helpers.CaptureStdout(t, func() { procs, failed = plan.launchServices() })

	// Assert
	if len(procs) != 2 || len(failed) != 0 {
		t.Errorf("launch must succeed without a record, got %d started, failed %v", len(procs), failed)
	}
}

func TestLaunchServices_UnknownStartTimeIsRecordedAsZero(t *testing.T) {
	// Arrange
	plan := twoServicePlan(t)
	stubDotnetLaunch(t, func(s DotnetServicePlan, env []string, logDir string) (*ManagedProcess, error) {
		return &ManagedProcess{Name: s.Name, PID: 7}, nil
	})
	dotnetStartTimeFn = func(pid int) (time.Time, error) { return time.Time{}, errors.New("ps failed") }

	// Act
	helpers.CaptureStdout(t, func() { plan.launchServices() })

	// Assert
	path, _ := dotnetRecordPathFn()
	records, _ := dotnet.ReadRecords(path)
	if len(records) != 2 || !records[0].Started.IsZero() {
		t.Errorf("expected records with a zero start time, got %+v", records)
	}
}
