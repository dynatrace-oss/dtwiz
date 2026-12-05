package otel

import (
	"bufio"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/dynatrace-oss/dtwiz/pkg/display"
	"github.com/dynatrace-oss/dtwiz/pkg/featureflags"
	"github.com/dynatrace-oss/dtwiz/pkg/installer"
	"github.com/dynatrace-oss/dtwiz/pkg/installer/otel/dotnet"
	"github.com/dynatrace-oss/dtwiz/pkg/logger"
)

type otelProcessInfo struct {
	pid              int
	binaryPath       string
	installDir       string
	command          string
	workingDir       string
	containerRuntime string // non-empty when the collector runs inside a container
	containerName    string // container name/ID used for restart
	containerCfgPath string // container-internal config path for copy-back after patch
}

func binaryPathFromPID(pid int) string {
	pidStr := strconv.Itoa(pid)
	var out []byte
	var err error
	if runtime.GOOS == "windows" {
		out, err = exec.Command("powershell", "-NoProfile", "-Command",
			fmt.Sprintf("(Get-CimInstance Win32_Process -Filter \"ProcessId=%s\").ExecutablePath", pidStr)).Output()
	} else {
		out, err = exec.Command("ps", "-p", pidStr, "-o", "args=").Output()
	}
	if err != nil {
		return ""
	}
	result := strings.TrimSpace(string(out))
	if runtime.GOOS == "windows" {
		if result == "" {
			return ""
		}
		return result
	}
	fields := strings.Fields(result)
	if len(fields) == 0 {
		return ""
	}
	return fields[0]
}

func javaAgentDir() string {
	agentPath, err := javaAgentPath()
	if err != nil {
		return ""
	}
	return filepath.Dir(agentPath)
}

// detectJavaProcessesFunc and enrichProcessesWithJPSFunc are package-level
// variables to allow overriding in tests.
var detectJavaProcessesFunc = detectJavaProcesses
var enrichProcessesWithJPSFunc = enrichProcessesWithJPS

// findInstrumentedJavaProcesses returns running Java processes that were
// started with dtwiz Java auto-instrumentation. It checks both the command
// line (for direct -javaagent usage) and open file descriptors (for
// JAVA_TOOL_OPTIONS injection, e.g. Gradle bootRun).
func findInstrumentedJavaProcesses() []DetectedProcess {
	agentPath, err := javaAgentPath()
	if err != nil {
		logger.Debug("could not resolve java agent path for process filter", "err", err)
		return []DetectedProcess{}
	}
	processes := detectJavaProcessesFunc()
	processes = enrichProcessesWithJPSFunc(processes)
	var instrumented []DetectedProcess
	for _, p := range processes {
		if strings.Contains(p.Command, agentPath) || jvmHasAgentLoaded(p.PID, agentPath) {
			instrumented = append(instrumented, p)
		}
	}
	logger.Debug("findInstrumentedJavaProcesses", "total", len(processes), "instrumented", len(instrumented))
	return instrumented
}

func candidateOtelDirs(infos []otelProcessInfo) []string {
	seen := map[string]bool{}
	var dirs []string
	add := func(d string) {
		if d == "" || seen[d] {
			return
		}
		if _, err := os.Stat(d); err == nil {
			logger.Debug("candidate OTel install dir found", "dir", d)
			seen[d] = true
			dirs = append(dirs, d)
		} else {
			logger.Debug("candidate OTel install dir not present", "dir", d)
		}
	}

	for _, info := range infos {
		add(info.installDir)
	}

	if home, err := os.UserHomeDir(); err == nil {
		add(filepath.Join(home, "opentelemetry"))
	}
	if cwd, err := os.Getwd(); err == nil {
		add(filepath.Join(cwd, "opentelemetry"))
	}

	return dirs
}

func killCollectorProcesses(procs []otelProcessInfo) string {
	var restartBinary string
	for _, p := range procs {
		if p.pid <= 0 {
			continue // installed but not running — nothing to kill
		}
		proc, err := os.FindProcess(p.pid)
		if err != nil {
			display.StepWarn(fmt.Sprintf("Could not find process %d", p.pid), err.Error())
			continue
		}
		if err := installer.KillAndWaitProcess(proc); err != nil {
			display.StepWarn(fmt.Sprintf("Could not kill process %d", p.pid), err.Error())
			continue
		}
		display.Detail("stopped collector (PID %d)", p.pid)
		if restartBinary == "" && p.binaryPath != "" {
			restartBinary = p.binaryPath
		}
	}
	return restartBinary
}

func removeWithRetry(path string) error {
	const maxAttempts = 5
	const delay = 500 * time.Millisecond

	var err error
	for i := range maxAttempts {
		if err = os.RemoveAll(path); err == nil {
			return nil
		}
		if i < maxAttempts-1 {
			logger.Debug("RemoveAll failed, retrying", "path", path, "attempt", i+1, "err", err)
			time.Sleep(delay)
		}
	}
	return err
}

// findNodeOtelDirs scans CWD (recursively) for .otel/ directories that contain
// a package.json with @opentelemetry in its content — these are directories
// created by dtwiz's Node.js auto-instrumentation installer. Parent directories
// are not scanned, mirroring scanProjectDirs behaviour.
func findNodeOtelDirs() []string {
	var dirs []string
	seen := map[string]bool{}

	cwd, err := os.Getwd()
	if err != nil {
		return nil
	}

	// checkDir tests whether dir contains a .otel/ child that is a valid
	// Node.js OTel directory. Returns true if found (and appends to dirs).
	// Deduplication uses the symlink-resolved path so that /tmp/.otel and
	// /private/tmp/.otel (same directory on macOS) are not listed twice.
	// mu guards dirs and seen since walkCandidateDirs calls this concurrently.
	var mu sync.Mutex
	checkDir := func(dir string, entries []os.DirEntry) bool {
		// Use entries (already read by walkCandidateDirs) to check for .otel/
		// without an extra Stat syscall.
		hasOtel := false
		for _, e := range entries {
			if e.Name() == ".otel" && e.IsDir() {
				hasOtel = true
				break
			}
		}
		if !hasOtel {
			return false
		}
		otelDir := filepath.Join(dir, ".otel")
		key := otelDir
		if resolved, err := filepath.EvalSymlinks(otelDir); err == nil {
			key = resolved
		}
		mu.Lock()
		if seen[key] {
			mu.Unlock()
			return false
		}
		seen[key] = true
		mu.Unlock()
		if isNodeOtelDir(otelDir) {
			logger.Debug("found Node.js .otel/ directory", "dir", otelDir)
			mu.Lock()
			dirs = append(dirs, otelDir)
			mu.Unlock()
			return true
		}
		return false
	}

	// walkCandidateDirs recursively checks dir and its children (skipping the
	// same ignored directories as scanProjectDirs).
	walkCandidateDirs(cwd, 0, func(dir string, entries []os.DirEntry) bool {
		checkDir(dir, entries)
		return false
	}, isIgnoredDir)

	// Directories dtwiz recorded when it created them, wherever they are.
	for _, otelDir := range registeredOtelDirs() {
		if filepath.Base(otelDir) != ".otel" || !isNodeOtelDir(otelDir) {
			continue
		}
		key := otelDir
		if resolved, err := filepath.EvalSymlinks(otelDir); err == nil {
			key = resolved
		}
		mu.Lock()
		if !seen[key] {
			seen[key] = true
			dirs = append(dirs, otelDir)
			logger.Debug("found registered Node.js .otel/ directory", "dir", otelDir)
		}
		mu.Unlock()
	}

	return dirs
}

// isNodeOtelDir checks if a directory is a dtwiz-created Node.js OTel
// instrumentation directory by verifying it contains a package.json
// with @opentelemetry in its content.
func isNodeOtelDir(dir string) bool {
	pkgPath := filepath.Join(dir, "package.json")
	data, err := os.ReadFile(pkgPath)
	if err != nil {
		return false
	}
	return strings.Contains(string(data), "@opentelemetry")
}

func printCollectorUninstallPreview(processes []otelProcessInfo, dirs []string) {
	if len(processes) == 0 && len(dirs) == 0 {
		return
	}
	display.Header("  OTel Collector")
	fmt.Println()
	if len(processes) > 0 {
		fmt.Println("  Processes that will be killed:")
		for _, p := range processes {
			hint := ""
			if p.binaryPath != "" {
				hint = "  (" + p.binaryPath + ")"
			}
			fmt.Printf("    ")
			display.ColorError.Printf("kill PID %d", p.pid)
			display.ColorMuted.Printf("%s\n", hint)
		}
		fmt.Println()
	} else {
		display.ColorMuted.Println("  No running collector processes found.")
		fmt.Println()
	}

	if len(dirs) > 0 {
		fmt.Println("  Directories that will be removed:")
		for _, d := range dirs {
			fmt.Printf("    ")
			display.ColorError.Printf("rm -rf %s\n", d)
		}
		fmt.Println()
	} else {
		display.ColorMuted.Println("  No installation directories found.")
		fmt.Println()
	}
}

type uninstallDecision int

const (
	uninstallAll           uninstallDecision = iota // remove collector and extension
	uninstallCollectorOnly                          // remove collector, keep extension
	uninstallCancelled
)

// promptUninstallDecisionFn is overridable in tests.
var promptUninstallDecisionFn = promptUninstallDecision

func promptUninstallDecision() (uninstallDecision, error) {
	if installer.AutoConfirm {
		return uninstallAll, nil
	}
	fmt.Println()
	display.ColorMessage.Println("  How do you want to proceed?")
	fmt.Println()
	fmt.Printf("    [1]  ")
	display.ColorError.Printf("Delete all")
	display.ColorMuted.Println("     — remove collector and OTel Host Monitoring extension (default)")
	fmt.Printf("    [2]  ")
	display.ColorDefault.Printf("Only collector")
	display.ColorMuted.Println(" — remove collector, keep extension on tenant")
	fmt.Printf("    [3]  ")
	display.ColorMuted.Println("Cancel")
	fmt.Println()
	display.ColorMessage.Print("  Selection [1]: ")

	answer, err := bufio.NewReader(os.Stdin).ReadString('\n')
	if err != nil {
		return uninstallCancelled, fmt.Errorf("reading selection: %w", err)
	}
	switch strings.TrimSpace(answer) {
	case "", "1":
		return uninstallAll, nil
	case "2":
		return uninstallCollectorOnly, nil
	default:
		return uninstallCancelled, nil
	}
}

// collectorToProcessInfo converts a collectorInstance to the otelProcessInfo type
// used by the kill/remove helpers.
func collectorToProcessInfo(c collectorInstance) otelProcessInfo {
	installDir := ""
	if c.binaryPath != "" {
		installDir = filepath.Dir(c.binaryPath)
	}
	return otelProcessInfo{
		pid:              c.pid,
		binaryPath:       c.binaryPath,
		installDir:       installDir,
		containerRuntime: c.containerRuntime,
		containerName:    c.containerName,
	}
}

// UninstallOtelCollector shows a list of Dynatrace OTel Collector instances,
// lets the user select which to remove, then kills the selected process(es) and
// deletes their installation directories.  It also removes dtwiz-installed
// runtime instrumentation artifacts (Node.js, Python, Java).
// If the user selects "Delete all", it also removes the OTel Host Monitoring
// extension from the tenant after local cleanup completes.
func UninstallOtelCollector(envURL, platformToken string, dryRun bool) error {
	display.Header("dtwiz · OpenTelemetry uninstall")

	// Find all Dynatrace OTel Collectors and let the user choose which to uninstall.
	dtCollectors := findDynatraceOtelCollectors()
	var processes []otelProcessInfo

	if len(dtCollectors) > 0 {
		display.ColorMessage.Println("  Collectors available for uninstall:")
		selected, err := selectCollectorForUninstall(dtCollectors)
		if err != nil {
			if errors.Is(err, installer.ErrInstallCancelled) {
				display.ColorDefault.Println("  Uninstall cancelled.")
				return installer.ErrInstallCancelled
			}
			return fmt.Errorf("reading selection: %w", err)
		}
		for _, c := range selected {
			processes = append(processes, collectorToProcessInfo(c))
		}
	}

	// Collector install directories derived from the selected processes.
	dirs := candidateOtelDirs(processes)

	// Node.js .otel/ directory artifacts.
	nodeOtelDirs := findNodeOtelDirs()

	// Go .otel/go/ artifacts and dtwiz's isolated otelc (flag-gated).
	goOtelDirs := findGoOtelDirs()
	goToolPath := isolatedOtelcPath()

	// .NET instrumentation, logs, launch record (flag-gated: untouched when off).
	var dotnetPaths []string
	var dotnetUnverified []dotnet.ServiceRecord
	if featureflags.IsEnabled(featureflags.DotNetOtel) {
		dotnetPaths = findDotnetArtifacts()
		_, dotnetUnverified, _ = scanDotnetServices()
	}

	logger.Debug("uninstall scan complete", "collectorProcesses", len(processes), "collectorDirs", len(dirs), "nodeOtelDirs", len(nodeOtelDirs))

	type runtimeResult struct {
		label string
		procs []DetectedProcess
	}
	var runtimeResults []runtimeResult
	anyRuntimeProcs := false
	for _, c := range runtimeCleaners {
		procs := c.DetectProcesses()
		// Treat nil as an error condition and skip this runtime.
		if procs == nil {
			logger.Debug("runtime process scan failed (skipped)", "runtime", c.Label())
			continue
		}
		for _, p := range procs {
			logger.Debug("instrumented process found", "runtime", c.Label(), "pid", p.PID, "command", p.Command)
		}
		logger.Debug("runtime process scan complete", "runtime", c.Label(), "matched", len(procs))
		runtimeResults = append(runtimeResults, runtimeResult{c.Label(), procs})
		if len(procs) > 0 {
			anyRuntimeProcs = true
		}
	}

	javaProcs := findInstrumentedJavaProcesses()
	agentDir := javaAgentDir()
	agentDirExists := false
	if agentDir != "" {
		if _, err := os.Stat(agentDir); err == nil {
			agentDirExists = true
		}
	}
	hasJavaCleanup := len(javaProcs) > 0 || agentDirExists

	if len(processes) == 0 && len(dirs) == 0 && !anyRuntimeProcs && !hasJavaCleanup && len(nodeOtelDirs) == 0 && len(goOtelDirs) == 0 && goToolPath == "" && len(dotnetPaths) == 0 && len(dotnetUnverified) == 0 {
		display.ColorDefault.Println("  Nothing to remove — no Dynatrace OTel Collectors or instrumentation artifacts found.")
		return nil
	}

	printCollectorUninstallPreview(processes, dirs)

	for _, r := range runtimeResults {
		if len(r.procs) > 0 {
			fmt.Printf("  Instrumented %s processes that will be stopped:\n", r.label)
			for _, p := range r.procs {
				fmt.Printf("    ")
				display.ColorError.Printf("stop PID %d", p.PID)
				display.ColorDefault.Printf("  (%s)\n", p.Command)
			}
			fmt.Println()
		}
	}

	if hasJavaCleanup {
		if len(javaProcs) > 0 {
			fmt.Println("  Instrumented Java processes that will be stopped:")
			for _, p := range javaProcs {
				desc := p.Command
				if p.Description != "" {
					desc = p.Description
				}
				fmt.Printf("    ")
				display.ColorError.Printf("stop PID %d", p.PID)
				display.ColorDefault.Printf("  (%s)\n", desc)
			}
			fmt.Println()
		}
		if agentDirExists {
			fmt.Println("  Java agent directory that will be removed:")
			fmt.Printf("    ")
			display.ColorError.Printf("rm -rf %s\n", agentDir)
			fmt.Println()
		}
	}

	display.PrintSectionDivider()

	printGoUninstallSection(goOtelDirs, goToolPath)
	printDotnetUninstallSection(dotnetPaths, dotnetUnverified)

	if len(nodeOtelDirs) > 0 {
		fmt.Println("  .otel/ directories that will be removed:")
		for _, d := range nodeOtelDirs {
			fmt.Printf("    ")
			display.ColorError.Printf("rm -rf %s\n", d)
		}
		fmt.Println()
	}

	fmt.Println("  Extension and OpenPipeline routes that will be removed from tenant:")
	fmt.Printf("    ")
	display.ColorError.Printf("delete  %s\n", otelHostMonitoringExtension)
	for _, sig := range grailSignals {
		fmt.Printf("    ")
		display.ColorError.Printf("delete  OpenPipeline %s route\n", sig.displayName)
	}
	fmt.Println()

	display.ColorMuted.Println("  " + strings.Repeat("─", 50))

	if dryRun {
		display.ColorDefault.Println("  [dry-run] No changes made.")
		return nil
	}

	var removeExtension bool
	decision, err := promptUninstallDecisionFn()
	if err != nil {
		return err
	}
	if decision == uninstallCancelled {
		display.ColorDefault.Println("  Uninstall cancelled.")
		return nil
	}
	removeExtension = decision == uninstallAll
	fmt.Println()

	for _, p := range processes {
		if p.pid > 0 {
			_ = display.RunStep("Stopped collector", func(*display.Step) error {
				killCollectorProcesses(processes)
				return nil
			})
			break
		}
	}

	for _, r := range runtimeResults {
		if len(r.procs) == 0 {
			continue
		}
		pids := make([]int, len(r.procs))
		for i, p := range r.procs {
			pids[i] = p.PID
		}
		logger.Debug("stopping runtime processes", "runtime", r.label, "count", len(pids))
		_ = display.RunStep(fmt.Sprintf("Stopped instrumented %s processes", r.label), func(*display.Step) error {
			stopProcesses(pids)
			return nil
		})
	}

	if len(javaProcs) > 0 {
		javaPIDs := make([]int, len(javaProcs))
		for i, p := range javaProcs {
			javaPIDs[i] = p.PID
		}
		logger.Debug("stopping instrumented java processes", "count", len(javaPIDs))
		_ = display.RunStep("Stopped instrumented Java processes", func(*display.Step) error {
			stopProcesses(javaPIDs)
			return nil
		})
	}

	removeAll := append(append([]string{}, dirs...), nodeOtelDirs...)
	if agentDirExists {
		removeAll = append(removeAll, agentDir)
	}
	if len(removeAll) > 0 {
		_ = display.RunStep("Removed installation directories", func(s *display.Step) error {
			removed := 0
			for _, d := range removeAll {
				if err := removeWithRetry(d); err != nil {
					display.StepWarn(fmt.Sprintf("Could not remove %s", d), err.Error())
					continue
				}
				display.Detail("removed %s", d)
				removed++
			}
			s.Detail("%d of %d", removed, len(removeAll))
			return nil
		})
	}

	if len(goOtelDirs) > 0 || goToolPath != "" {
		_ = display.RunStep("Removed Go instrumentation", func(*display.Step) error {
			removeGoArtifacts(goOtelDirs, goToolPath)
			return nil
		})
	}
	if len(dotnetPaths) > 0 {
		_ = display.RunStep("Removed .NET instrumentation", func(*display.Step) error {
			removeDotnetArtifacts(dotnetPaths)
			return nil
		})
	}
	defer pruneOtelRegistry()

	if removeExtension {
		deactivateHostMonitoringExtensionFn(envURL, platformToken)
	}

	return nil
}
