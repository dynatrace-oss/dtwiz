package otel

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/dynatrace-oss/dtwiz/pkg/display"
	"github.com/dynatrace-oss/dtwiz/pkg/installer"
	"github.com/dynatrace-oss/dtwiz/pkg/logger"
)

// standaloneRuntime describes a runtime that is instrumented through an
// InstrumentationPlan against an already running collector.
type standaloneRuntime struct {
	// name is the runtime name as inferRuntimeFromPath and detectedProject use it.
	name string
	// detect scans roots for projects of this runtime only.
	detect func(roots []string) []detectedProject
	// matchProcesses annotates projects with the PIDs of their running processes.
	matchProcesses func(projects []ScannedProject)
}

var goStandaloneRuntime = standaloneRuntime{
	name:   "Go",
	detect: detectGoRuntimeProjects,
	matchProcesses: func(projects []ScannedProject) {
		matchProcessesToProjects(projects, detectGoProcesses())
	},
}

var dotnetStandaloneRuntime = standaloneRuntime{
	name:   dotNetRuntimeName,
	detect: detectDotNetRuntimeProjects,
	matchProcesses: func(projects []ScannedProject) {
		matchDotNetProcessesToProjects(projects, detectDotNetProcesses())
	},
}

// promptProjectSelectionFn is replaced in tests; the real prompt reads stdin.
var promptProjectSelectionFn = promptProjectSelection

// InstallOtelGo instruments a Go project against the existing OTel Collector.
// It returns the follow-up of the plan for the post-install watch footer.
func InstallOtelGo(envURL, token, platformToken, serviceName, projectPath string, dryRun bool) (installer.FollowUp, error) {
	return installStandaloneRuntime(goStandaloneRuntime, envURL, token, platformToken, serviceName, projectPath, dryRun)
}

// InstallOtelDotnet instruments a .NET project against the existing OTel Collector.
// It returns the follow-up of the plan for the post-install watch footer.
func InstallOtelDotnet(envURL, token, platformToken, serviceName, projectPath string, dryRun bool) (installer.FollowUp, error) {
	return installStandaloneRuntime(dotnetStandaloneRuntime, envURL, token, platformToken, serviceName, projectPath, dryRun)
}

// installStandaloneRuntime instruments one project of a single runtime against
// the existing collector. It never installs, replaces or stops a collector: the
// endpoint comes from the existing collector config (default port 4318) and a
// warning is printed afterwards when nothing listens there. It returns the
// follow-up of the plan, which is zero after a dry run, a decline or an error.
func installStandaloneRuntime(rt standaloneRuntime, envURL, token, platformToken, serviceName, projectPath string, dryRun bool) (installer.FollowUp, error) {
	proj, err := resolveStandaloneProject(rt, projectPath)
	if err != nil {
		return installer.FollowUp{}, err
	}

	port := otlpHTTPPortFromConfig(findExistingCollectorConfig())
	collectorEndpoint := fmt.Sprintf("http://127.0.0.1:%d", port)
	logger.Debug("standalone instrumentation target", "runtime", rt.name, "project", proj.Path, "endpoint", collectorEndpoint)

	plan := createRuntimePlanFn(proj, port, token, envURL, platformToken)
	if plan == nil {
		return installer.FollowUp{}, fmt.Errorf("no %s service found to instrument in %s", rt.name, proj.Path)
	}
	recordServiceName(plan, serviceName)

	fmt.Println()
	display.ColorMessage.Printf("  %s auto-instrumentation\n", plan.Runtime())
	plan.PrintPlanSteps()
	fmt.Println()

	if dryRun {
		display.PrintStatusLine("dry-run", "no changes made", display.ColorMuted)
		return installer.FollowUp{}, nil
	}

	ok, err := installer.ConfirmProceed("  Proceed with installation?")
	if err != nil {
		return installer.FollowUp{}, fmt.Errorf("reading confirmation: %w", err)
	}
	if !ok {
		fmt.Println("  Installation cancelled.")
		return installer.FollowUp{}, installer.ErrInstallCancelled
	}
	fmt.Println()

	followUp, err := plan.Execute()
	if err != nil {
		return installer.FollowUp{}, err
	}
	warnIfCollectorUnreachable(collectorEndpoint)
	return followUp, nil
}

// resolveStandaloneProject returns the project to instrument: the one at
// projectPath when given, otherwise one picked from a scan of the runtime.
func resolveStandaloneProject(rt standaloneRuntime, projectPath string) (detectedProject, error) {
	if projectPath != "" {
		if _, err := os.Stat(projectPath); err != nil {
			return detectedProject{}, fmt.Errorf("project path not found: %s", projectPath)
		}
		if inferRuntimeFromPath(projectPath) != rt.name {
			return detectedProject{}, fmt.Errorf("could not detect %s project at path: %s", rt.name, projectPath)
		}
		projects := []ScannedProject{{Path: filepath.Clean(projectPath)}}
		rt.matchProcesses(projects)
		return detectedProject{ScannedProject: projects[0], Runtime: rt.name}, nil
	}

	detected := rt.detect(defaultScanRoots())
	logger.Debug("detected projects", "runtime", rt.name, "count", len(detected))
	if len(detected) == 0 {
		msg := fmt.Sprintf("no %s projects detected", rt.name)
		display.PrintStatusLine("error", msg, display.ColorError)
		return detectedProject{}, fmt.Errorf("%s", msg)
	}

	scanned := make([]ScannedProject, len(detected))
	for i, d := range detected {
		scanned[i] = d.ScannedProject
	}
	sel := promptProjectSelectionFn(rt.name, scanned)
	if sel == nil {
		logger.Debug("user skipped project selection")
		return detectedProject{}, installer.ErrInstallCancelled
	}
	for _, d := range detected {
		if d.Path == sel.Path {
			return d, nil
		}
	}
	return detectedProject{ScannedProject: *sel, Runtime: rt.name}, nil
}

// recordServiceName stores a non-empty service name in the plan's base
// environment, as InstallOtelPython does. Each launched service is then named
// from its own entrypoint and overwrites this value, so it does not rename them
// (known limitation shared with otel-python and otel-node).
func recordServiceName(plan InstrumentationPlan, serviceName string) {
	if serviceName == "" {
		return
	}
	switch p := plan.(type) {
	case *GoInstrumentationPlan:
		if p.EnvVars == nil {
			p.EnvVars = map[string]string{}
		}
		p.EnvVars["OTEL_SERVICE_NAME"] = serviceName
	case *DotnetInstrumentationPlan:
		if p.EnvVars == nil {
			p.EnvVars = map[string]string{}
		}
		p.EnvVars["OTEL_SERVICE_NAME"] = serviceName
	}
}
