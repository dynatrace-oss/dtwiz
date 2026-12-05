package otel

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/dynatrace-oss/dtwiz/pkg/featureflags"
	"github.com/dynatrace-oss/dtwiz/pkg/installer/otel/dotnet"
	"github.com/dynatrace-oss/dtwiz/pkg/logger"
	"github.com/dynatrace-oss/dtwiz/test/helpers"
)

var testStart = time.Date(2026, 12, 3, 10, 0, 0, 0, time.UTC)

// dotnetHome points the .NET seams at a temporary "home" with the
// instrumentation, log directory and record in place, and returns its paths.
type dotnetHome struct{ base, root, logs, record string }

func newDotnetHome(t *testing.T) dotnetHome {
	t.Helper()
	featureflags.SetCLIOverrideForTest(t, featureflags.DotNetOtel, true)
	base := filepath.Join(t.TempDir(), ".opentelemetry")
	h := dotnetHome{
		base:   base,
		root:   filepath.Join(base, "dotnet"),
		logs:   filepath.Join(base, "dotnet-logs"),
		record: filepath.Join(base, "dtwiz", "dotnet-services.json"),
	}
	oldRoot, oldLogs, oldRec := dotnetRootFn, dotnetLogDirFn, dotnetRecordPathFn
	oldStart, oldList := dotnetStartTimeFn, listProcessesFn
	t.Cleanup(func() {
		dotnetRootFn, dotnetLogDirFn, dotnetRecordPathFn = oldRoot, oldLogs, oldRec
		dotnetStartTimeFn, listProcessesFn = oldStart, oldList
	})
	dotnetRootFn = func() (string, error) { return h.root, nil }
	dotnetLogDirFn = func() (string, error) { return h.logs, nil }
	dotnetRecordPathFn = func() (string, error) { return h.record, nil }
	return h
}

func (h dotnetHome) populate(t *testing.T) {
	t.Helper()
	writeTree(t, h.root, map[string]string{"VERSION": "1.0.0", "net/x.dll": "x"})
	writeTree(t, h.logs, map[string]string{"api.log": "log", "auto-instrumentation/a.log": "log"})
}

func recordService(t *testing.T, h dotnetHome, name string, pid int, started time.Time) {
	t.Helper()
	rec := dotnet.ServiceRecord{Name: name, Dir: "/src/" + name, Library: "/src/" + name + "/bin/" + name + ".dll", PID: pid, Started: started}
	if err := dotnet.AddRecord(h.record, rec); err != nil {
		t.Fatal(err)
	}
}

func TestFindDotnetArtifacts_ListsExistingPaths(t *testing.T) {
	// Arrange
	h := newDotnetHome(t)
	h.populate(t)
	recordService(t, h, "api", 1, testStart)

	// Act
	got := findDotnetArtifacts()

	// Assert
	if len(got) != 3 {
		t.Fatalf("expected instrumentation, logs and record, got %v", got)
	}
}

func TestFindDotnetArtifacts_OnlyLogsRemain(t *testing.T) {
	// Arrange
	h := newDotnetHome(t)
	writeTree(t, h.logs, map[string]string{"api.log": "log"})

	// Act
	got := findDotnetArtifacts()

	// Assert
	if len(got) != 1 || got[0] != h.logs {
		t.Errorf("expected only the log directory, got %v", got)
	}
}

func TestFindDotnetArtifacts_NothingInstalled(t *testing.T) {
	// Arrange
	newDotnetHome(t)

	// Act
	got := findDotnetArtifacts()

	// Assert
	if len(got) != 0 {
		t.Errorf("expected nothing, got %v", got)
	}
}

func TestDotnetCleaner_StopsOnlyProcessesMatchingPIDAndStartTime(t *testing.T) {
	// Arrange
	h := newDotnetHome(t)
	recordService(t, h, "api", 100, testStart)      // ours, still running
	recordService(t, h, "web", 200, testStart)      // PID reused by another process
	recordService(t, h, "gone", 300, testStart)     // exited
	recordService(t, h, "noinfo", 400, time.Time{}) // start time never known
	listProcessesFn = func() []DetectedProcess {
		return []DetectedProcess{
			{PID: 100, Command: "dotnet /src/api/bin/api.dll"},
			{PID: 150, Command: "dotnet /src/api/bin/api.dll"}, // the user's own run of the same library
			{PID: 200, Command: "vim notes.txt"},
			{PID: 400, Command: "dotnet /src/noinfo/bin/noinfo.dll"},
		}
	}
	dotnetStartTimeFn = func(pid int) (time.Time, error) {
		switch pid {
		case 100, 400:
			return testStart.Add(time.Second), nil
		case 150:
			return testStart.Add(time.Hour), nil
		default:
			return testStart.Add(48 * time.Hour), nil
		}
	}

	// Act
	got := dotnetCleaner{}.DetectProcesses()

	// Assert
	if len(got) != 1 || got[0].PID != 100 {
		t.Errorf("expected only PID 100, got %+v", got)
	}
}

func TestDotnetCleaner_UnknownStartTimeIsNotStopped(t *testing.T) {
	// Arrange
	h := newDotnetHome(t)
	recordService(t, h, "api", 100, testStart)
	listProcessesFn = func() []DetectedProcess { return []DetectedProcess{{PID: 100, Command: "dotnet api.dll"}} }
	dotnetStartTimeFn = func(pid int) (time.Time, error) { return time.Time{}, os.ErrNotExist }

	// Act
	matched, unverified, ok := scanDotnetServices()

	// Assert
	if !ok || len(matched) != 0 || len(unverified) != 1 || unverified[0].Name != "api" {
		t.Errorf("matched = %v, unverified = %v, ok = %v", matched, unverified, ok)
	}
}

func TestDotnetCleaner_NoRecordsMeansNoProcessScan(t *testing.T) {
	// Arrange
	newDotnetHome(t)
	listProcessesFn = func() []DetectedProcess {
		t.Error("the process list must not be read when nothing is recorded")
		return nil
	}

	// Act
	got := dotnetCleaner{}.DetectProcesses()

	// Assert
	if got == nil || len(got) != 0 {
		t.Errorf("expected an empty non-nil list, got %v", got)
	}
}

func TestDotnetCleaner_ScanFailureSkipsRuntime(t *testing.T) {
	// Arrange
	h := newDotnetHome(t)
	recordService(t, h, "api", 100, testStart)
	listProcessesFn = func() []DetectedProcess { return nil }

	// Act
	got := dotnetCleaner{}.DetectProcesses()

	// Assert
	if got != nil {
		t.Errorf("expected nil when the process scan fails, got %v", got)
	}
}

func TestDotnetCleanerRegistered(t *testing.T) {
	// Act
	found := false
	for _, c := range runtimeCleaners {
		if c.Label() == ".NET" {
			found = true
		}
	}

	// Assert
	if !found {
		t.Error(".NET cleaner is not registered")
	}
}

func TestRemoveDotnetArtifacts_RemovesAllAndEmptyParent(t *testing.T) {
	// Arrange
	h := newDotnetHome(t)
	h.populate(t)
	recordService(t, h, "api", 1, testStart)
	paths := findDotnetArtifacts()
	// Per-path removals are shown with -v only.
	t.Cleanup(func() { logger.Init(false, 0) })
	logger.Init(false, 1)

	// Act
	out := helpers.CaptureStdout(t, func() { removeDotnetArtifacts(paths) })

	// Assert
	if _, err := os.Stat(h.base); !os.IsNotExist(err) {
		t.Errorf("expected the empty parent directory to be removed, stat error = %v", err)
	}
	if !strings.Contains(out, "removed "+h.root) || !strings.Contains(out, "removed "+h.logs) {
		t.Errorf("each removal must be reported, got %q", out)
	}
}

func TestRemoveDotnetArtifacts_KeepsOtherRuntimes(t *testing.T) {
	// Arrange
	h := newDotnetHome(t)
	h.populate(t)
	writeTree(t, h.base, map[string]string{"java/agent.jar": "jar"})
	paths := findDotnetArtifacts()

	// Act
	helpers.CaptureStdout(t, func() { removeDotnetArtifacts(paths) })

	// Assert
	if _, err := os.Stat(filepath.Join(h.base, "java", "agent.jar")); err != nil {
		t.Errorf("other runtime files must stay: %v", err)
	}
	if _, err := os.Stat(h.root); !os.IsNotExist(err) {
		t.Error("the .NET instrumentation must be removed")
	}
}

func TestRemoveDotnetArtifacts_DoesNotTouchProjects(t *testing.T) {
	// Arrange
	h := newDotnetHome(t)
	h.populate(t)
	project := t.TempDir()
	writeTree(t, project, map[string]string{"Api.csproj": "<Project/>", "bin/Debug/Api.dll": "x", "obj/a.txt": "x"})
	paths := findDotnetArtifacts()

	// Act
	helpers.CaptureStdout(t, func() { removeDotnetArtifacts(paths) })

	// Assert
	for _, f := range []string{"Api.csproj", "bin/Debug/Api.dll", "obj/a.txt"} {
		if _, err := os.Stat(filepath.Join(project, filepath.FromSlash(f))); err != nil {
			t.Errorf("project file %s must stay: %v", f, err)
		}
	}
}

func TestRemoveDotnetArtifacts_MissingPathDoesNotFail(t *testing.T) {
	// Arrange
	h := newDotnetHome(t)

	// Act
	out := helpers.CaptureStdout(t, func() { removeDotnetArtifacts([]string{h.root}) })

	// Assert
	if strings.Contains(out, "Warning") {
		t.Errorf("an already absent path must not warn, got %q", out)
	}
}

func TestPrintDotnetUninstallSection_ListsPathsAndUnverified(t *testing.T) {
	// Arrange
	paths := []string{"/h/.opentelemetry/dotnet", "/h/.opentelemetry/dotnet-logs"}
	unverified := []dotnet.ServiceRecord{{Name: "api", PID: 9}}

	// Act
	out := captureActivationOutput(t, func() { printDotnetUninstallSection(paths, unverified) })

	// Assert
	for _, want := range append(paths, "api", "PID 9", "will not be stopped") {
		if !strings.Contains(out, want) {
			t.Errorf("section is missing %q in %q", want, out)
		}
	}
}

func TestPrintDotnetUninstallSection_EmptyPrintsNothing(t *testing.T) {
	// Act
	out := helpers.CaptureStdout(t, func() { printDotnetUninstallSection(nil, nil) })

	// Assert
	if out != "" {
		t.Errorf("expected no output, got %q", out)
	}
}

func TestRemoveDotnetArtifacts_SecondRunFindsNothing(t *testing.T) {
	// Arrange
	h := newDotnetHome(t)
	h.populate(t)
	recordService(t, h, "api", 1, testStart)
	helpers.CaptureStdout(t, func() { removeDotnetArtifacts(findDotnetArtifacts()) })

	// Act
	got := findDotnetArtifacts()

	// Assert
	if len(got) != 0 {
		t.Errorf("expected nothing left, got %v", got)
	}
}

func TestUninstallOtelCollector_DotnetDryRun(t *testing.T) {
	// Arrange
	h := newDotnetHome(t)
	h.populate(t)
	recordService(t, h, "api", 100, testStart)
	setHome(t)
	origDetect, origEnrich, origCleaners := detectJavaProcessesFunc, enrichProcessesWithJPSFunc, runtimeCleaners
	detectJavaProcessesFunc = func() []DetectedProcess { return []DetectedProcess{} }
	enrichProcessesWithJPSFunc = func(procs []DetectedProcess) []DetectedProcess { return procs }
	runtimeCleaners = []RuntimeCleaner{dotnetCleaner{}}
	t.Cleanup(func() {
		detectJavaProcessesFunc, enrichProcessesWithJPSFunc, runtimeCleaners = origDetect, origEnrich, origCleaners
	})
	listProcessesFn = func() []DetectedProcess {
		return []DetectedProcess{{PID: 100, Command: "dotnet /src/api/bin/api.dll"}}
	}
	dotnetStartTimeFn = func(pid int) (time.Time, error) { return testStart, nil }
	chdir(t, t.TempDir())

	// Act
	out := stripANSI(captureActivationOutput(t, func() {
		_ = UninstallOtelCollector("https://env.example.com", "dt0s16.test", true)
	}))

	// Assert
	for _, want := range []string{".NET instrumentation files that will be removed", h.root, h.logs, "Instrumented .NET processes that will be stopped"} {
		if !strings.Contains(out, want) {
			t.Errorf("preview should contain %q:\n%s", want, out)
		}
	}
	if _, err := os.Stat(h.root); err != nil {
		t.Error("dry-run must not delete anything")
	}
}

func TestUninstallOtelCollector_DryRunShowsTheSamePlanAsARealRun(t *testing.T) {
	// Arrange
	h := newDotnetHome(t)
	h.populate(t)
	recordService(t, h, "api", 100, testStart)
	setHome(t)
	origDetect, origEnrich, origCleaners, origPrompt := detectJavaProcessesFunc, enrichProcessesWithJPSFunc, runtimeCleaners, promptUninstallDecisionFn
	detectJavaProcessesFunc = func() []DetectedProcess { return []DetectedProcess{} }
	enrichProcessesWithJPSFunc = func(procs []DetectedProcess) []DetectedProcess { return procs }
	runtimeCleaners = []RuntimeCleaner{dotnetCleaner{}}
	promptUninstallDecisionFn = func() (uninstallDecision, error) { return uninstallCancelled, nil }
	t.Cleanup(func() {
		detectJavaProcessesFunc, enrichProcessesWithJPSFunc, runtimeCleaners, promptUninstallDecisionFn = origDetect, origEnrich, origCleaners, origPrompt
	})
	listProcessesFn = func() []DetectedProcess {
		return []DetectedProcess{{PID: 100, Command: "dotnet /src/api/bin/api.dll"}}
	}
	dotnetStartTimeFn = func(pid int) (time.Time, error) { return testStart, nil }
	chdir(t, t.TempDir())
	run := func(dryRun bool) string {
		return stripANSI(helpers.CaptureStdout(t, func() {
			_ = UninstallOtelCollector("https://env.example.com", "dt0s16.test", dryRun)
		}))
	}

	// Act
	dry := run(true)
	real := run(false)

	// Assert
	const marker = "[dry-run] No changes made."
	if got := strings.TrimSpace(strings.Replace(dry, marker, "", 1)); got != strings.TrimSpace(real) {
		t.Errorf("dry-run plan differs from the real run.\n--- dry-run ---\n%s\n--- real ---\n%s", dry, real)
	}
}

func TestDotnetCleaner_FlagOffDetectsNothing(t *testing.T) {
	// Arrange
	h := newDotnetHome(t)
	recordService(t, h, "api", 100, testStart)
	featureflags.SetCLIOverrideForTest(t, featureflags.DotNetOtel, false)
	listProcessesFn = func() []DetectedProcess {
		t.Error("process list must not be read when the flag is off")
		return nil
	}

	// Act
	got := dotnetCleaner{}.DetectProcesses()

	// Assert
	if got != nil {
		t.Errorf("expected nil with the flag off, got %v", got)
	}
}

func TestUninstallOtelCollector_FlagOffIgnoresDotnetArtifacts(t *testing.T) {
	// Arrange
	h := newDotnetHome(t)
	h.populate(t)
	recordService(t, h, "api", 100, testStart)
	featureflags.SetCLIOverrideForTest(t, featureflags.DotNetOtel, false)
	setHome(t)
	origDetect, origEnrich, origCleaners := detectJavaProcessesFunc, enrichProcessesWithJPSFunc, runtimeCleaners
	detectJavaProcessesFunc = func() []DetectedProcess { return []DetectedProcess{} }
	enrichProcessesWithJPSFunc = func(procs []DetectedProcess) []DetectedProcess { return procs }
	runtimeCleaners = []RuntimeCleaner{dotnetCleaner{}}
	t.Cleanup(func() {
		detectJavaProcessesFunc, enrichProcessesWithJPSFunc, runtimeCleaners = origDetect, origEnrich, origCleaners
	})
	listProcessesFn = func() []DetectedProcess {
		return []DetectedProcess{{PID: 100, Command: "dotnet /src/api/bin/api.dll"}}
	}
	dotnetStartTimeFn = func(pid int) (time.Time, error) { return testStart, nil }
	chdir(t, t.TempDir())

	// Act
	out := stripANSI(captureActivationOutput(t, func() {
		_ = UninstallOtelCollector("https://env.example.com", "dt0s16.test", true)
	}))

	// Assert
	if strings.Contains(out, ".NET") {
		t.Errorf("no .NET section expected with the flag off:\n%s", out)
	}
	for _, p := range []string{h.root, h.logs, h.record} {
		if _, err := os.Stat(p); err != nil {
			t.Errorf("%s must be left alone with the flag off: %v", p, err)
		}
	}
}
