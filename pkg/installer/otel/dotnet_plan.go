package otel

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"syscall"

	"github.com/dynatrace-oss/dtwiz/pkg/display"
	"github.com/dynatrace-oss/dtwiz/pkg/installer"
	"github.com/dynatrace-oss/dtwiz/pkg/installer/internal/otelguide"
	"github.com/dynatrace-oss/dtwiz/pkg/installer/otel/dotnet"
	"github.com/dynatrace-oss/dtwiz/pkg/installer/otel/environment"
	"github.com/dynatrace-oss/dtwiz/pkg/logger"
)

// dotnetAutoLogDirVar names the directory the instrumentation writes its logs to.
const dotnetAutoLogDirVar = "OTEL_DOTNET_AUTO_LOG_DIRECTORY"

// dotnetInstaller installs the upstream instrumentation; *dotnet.Installer
// implements it and tests replace it.
type dotnetInstaller interface {
	Archive() (dotnet.Archive, error)
	ActivationEnv() (map[string]string, error)
	Install(ctx context.Context) (dotnet.Result, error)
	Installed() (version string, ok bool)
}

// Seams replaced in tests.
var dotnetNewInstallerFn = newDotnetInstaller

func newDotnetInstaller() (dotnetInstaller, error) {
	root, err := dotnet.DefaultRoot()
	if err != nil {
		return nil, err
	}
	return &dotnet.Installer{
		Root:   root,
		Source: dotnet.DefaultSource(),
		Client: httpClient,
		GOOS:   runtime.GOOS,
		GOARCH: runtime.GOARCH,
		Libc:   func() string { return dotnet.DetectLibc(runCombinedOutput) },
		Attestation: dotnet.Attestation{
			LookPath: func(file string) (string, error) { return installer.ExecLookPath(file) },
			Run:      runCombinedOutput,
		},
	}, nil
}

// runCombinedOutput runs a command and returns stdout and stderr together.
func runCombinedOutput(name string, args ...string) (string, error) {
	out, err := exec.Command(name, args...).CombinedOutput()
	return string(out), err
}

// DotnetServicePlan is one service of a .NET project and what the plan does with it.
type DotnetServicePlan struct {
	dotnet.Service
	// Instrumented is true when the service will be instrumented.
	Instrumented bool
	// Note says why the service is skipped, or qualifies an instrumented one.
	Note string
	// ServiceName is the service name the instrumented service reports.
	ServiceName string
	// Build says which library the service is launched from and whether it is
	// built first. Only set for instrumented services.
	Build dotnet.BuildInfo
	// LaunchCommand is the command that starts the service, run from the
	// project directory with the plan's environment.
	LaunchCommand string
	// BuildFailed is set when the build of the service failed; such a service
	// is not launched.
	BuildFailed bool
}

// DotnetInstrumentationPlan prepares the machine for instrumenting a .NET
// project: it checks prerequisites and installs the OpenTelemetry .NET
// automatic instrumentation. Launching the services is a later step, so a
// successful execution still ends in the manual-steps outcome.
type DotnetInstrumentationPlan struct {
	Project  ScannedProject
	Services []DotnetServicePlan
	// ManualReason is set when nothing can be instrumented automatically.
	ManualReason string
	// Dir is the install directory of the instrumentation.
	Dir string
	// ArchiveName is the release archive for this machine.
	ArchiveName string
	// EnvVars is the environment the instrumented services are launched with,
	// without the per-service OTEL_SERVICE_NAME.
	EnvVars map[string]string
	// InstalledVersion is the version found in Dir when the plan was built, or "".
	InstalledVersion string
	// CollectorEndpoint is the local collector the services send to.
	CollectorEndpoint string
	// ManualEnvVars is the exporter environment printed in the manual steps:
	// the local collector as OTLP endpoint, without activation variables, a
	// service name or any token.
	ManualEnvVars map[string]string

	installer dotnetInstaller
}

// Runtime returns the runtime name shown in the flow.
func (p *DotnetInstrumentationPlan) Runtime() string { return dotNetRuntimeName }

// buildDotnetInstrumentationPlan checks the prerequisites for the services of
// the project and builds the plan. It uses no network and changes nothing.
func buildDotnetInstrumentationPlan(proj detectedProject, collectorEndpoint string) *DotnetInstrumentationPlan {
	plan := &DotnetInstrumentationPlan{Project: proj.ScannedProject, CollectorEndpoint: collectorEndpoint}
	plan.ManualEnvVars = dotnetManualEnv(collectorEndpoint)

	discovery := dotNetDiscovery(proj.ScannedProject)
	services := discovery.Services
	if len(services) == 0 {
		plan.ManualReason = "no runnable .NET service was found in the project"
		return plan
	}
	if len(discovery.AppHosts) > 0 {
		// An Aspire app gets its endpoints, connection strings and
		// dependencies from the AppHost; its services do not run on their own.
		note := "started by the Aspire AppHost " + discovery.AppHosts[0]
		for _, svc := range services {
			plan.Services = append(plan.Services, DotnetServicePlan{Service: svc, Note: note})
		}
		plan.ManualReason = fmt.Sprintf("this is an Aspire app: the AppHost %s starts the services with their connection strings and dependencies, so they are not launched one by one. Start the AppHost with the instrumentation environment instead", discovery.AppHosts[0])
		return plan
	}

	prereq := dotnet.CheckPrerequisites(services)
	for _, c := range prereq.Services {
		sp := DotnetServicePlan{Service: c.Service, Instrumented: c.Instrumented, Note: c.Note}
		if c.Instrumented {
			sp.ServiceName = environment.NormalizeServiceName(c.Service.Name)
		}
		plan.Services = append(plan.Services, sp)
	}
	if prereq.DotnetMissing {
		plan.ManualReason = ".NET is not installed (dotnet was not found on PATH); install it from " + dotnet.DownloadURL
		return plan
	}

	inst, err := dotnetNewInstallerFn()
	if err != nil {
		plan.ManualReason = err.Error()
		return plan
	}
	archive, err := inst.Archive()
	if err != nil {
		plan.ManualReason = err.Error()
		return plan
	}
	if !plan.anyInstrumented() {
		plan.ManualReason = dotnetGenericManualReason
		return plan
	}

	plan.installer = inst
	plan.ArchiveName = archive.Name
	plan.resolveBuilds(proj.Path)
	if dir, err := dotnet.DefaultRoot(); err == nil {
		plan.Dir = dir
		plan.EnvVars = environment.GenerateBaseOtelEnvVars(collectorEndpoint, "")
		delete(plan.EnvVars, "OTEL_SERVICE_NAME")
		for k, v := range dotnet.ActivationEnv(dir, archive) {
			plan.EnvVars[k] = v
		}
		// The instrumentation logs to a system directory by default and aborts
		// the application when that is not writable; keep the user's own choice.
		if os.Getenv(dotnetAutoLogDirVar) == "" {
			if logDir, err := dotnetLogDirFn(); err == nil {
				plan.EnvVars[dotnetAutoLogDirVar] = dotnet.InstrumentationLogDir(logDir)
			}
		}
	}
	if v, ok := inst.Installed(); ok {
		plan.InstalledVersion = v
	}
	logger.Debug("dotnet instrumentation plan built", "project", proj.Path, "services", len(plan.Services), "installed", plan.InstalledVersion)
	return plan
}

func (p *DotnetInstrumentationPlan) anyInstrumented() bool {
	for _, s := range p.Services {
		if s.Instrumented {
			return true
		}
	}
	return false
}

// resolveBuilds decides, for each instrumented service, whether it must be
// built and which library it is launched from.
func (p *DotnetInstrumentationPlan) resolveBuilds(projectDir string) {
	newest, complete := dotnet.NewestSource(projectDir)
	for i := range p.Services {
		s := &p.Services[i]
		if !s.Instrumented {
			continue
		}
		s.Build = dotnet.ResolveBuild(s.Service, newest, complete)
		s.LaunchCommand = dotnetLaunchCommand(projectDir, s.Build.Library, s.Service)
	}
}

// PrintPlanSteps lists what the plan will do, in order: download and verify,
// stop, build, and launch each supported service. It creates and changes
// nothing. Stopping, building and launching are not performed yet, which the
// last line says.
func (p *DotnetInstrumentationPlan) PrintPlanSteps() {
	fmt.Printf("     Project: %s\n", p.Project.Path)
	if p.ManualReason != "" {
		p.printSkipped()
		fmt.Printf("     Method:  manual — %s\n", p.ManualReason)
		fmt.Println("     The application is not instrumented automatically; manual steps are printed after the collector is installed.")
		fmt.Println("     The OTel Collector is still installed.")
		return
	}

	if p.InstalledVersion != "" {
		fmt.Printf("     Use installed OpenTelemetry .NET instrumentation %s in %s\n", p.InstalledVersion, p.Dir)
	} else {
		fmt.Printf("     Download %s to %s\n", p.ArchiveName, p.Dir)
		fmt.Println("     Verify sha256 against checksums.txt, and the release attestation when the GitHub CLI is signed in")
	}
	if len(p.Project.RunningProcessIDs) > 0 {
		pidStrs := make([]string, len(p.Project.RunningProcessIDs))
		for i, pid := range p.Project.RunningProcessIDs {
			pidStrs[i] = strconv.Itoa(pid)
		}
		fmt.Printf("     Stop running processes (PIDs: %s) and their dotnet run/watch parents\n", strings.Join(pidStrs, ", "))
	}
	p.printBuilds()
	fmt.Println("     Launch:")
	for _, s := range p.Services {
		if !s.Instrumented {
			continue
		}
		detail := "service: " + s.ServiceName
		if s.Build.Existing {
			detail += ", existing build"
		}
		if s.Note != "" {
			detail += ", note: " + s.Note
		}
		fmt.Printf("       %s  (%s)\n", s.LaunchCommand, detail)
	}
	p.printLaunchNotes()
	p.printSkipped()
	if p.anySkipped() {
		fmt.Println("     Services that are not instrumented automatically are not built or launched; manual steps are printed after the run.")
	}
	if len(p.Project.RunningProcessIDs) > 0 {
		fmt.Println("     Services start with the current environment and without launch profiles (launchSettings.json) apart from the address; settings of the stopped processes are not carried over.")
	}
}

// printLaunchNotes says what the launch steps imply that the list alone does
// not: every listed service starts, and where the output goes.
func (p *DotnetInstrumentationPlan) printLaunchNotes() {
	count := 0
	for _, s := range p.Services {
		if s.Instrumented {
			count++
		}
	}
	if count == 0 {
		return
	}
	fmt.Println("     Every service listed above is launched, whether or not it is running now.")
	fmt.Println("     Each service listens on the HTTP address of its launch profile, or on a free port when that is taken or missing.")
	if dir, err := dotnetLogDirFn(); err == nil {
		fmt.Printf("     Output of the services and of the instrumentation goes to %s\n", dir)
	}
}

// printBuilds lists the services that are built before they are launched. The
// build runs without the instrumentation environment.
func (p *DotnetInstrumentationPlan) printBuilds() {
	header := false
	for _, s := range p.Services {
		if !s.Instrumented || !s.Build.NeedsBuild() {
			continue
		}
		if !header {
			fmt.Println("     Build (without instrumentation):")
			header = true
		}
		line := "dotnet build " + relativeTo(p.Project.Path, s.ProjectFile)
		if s.Build.Stale {
			line += "  (sources changed since the last build)"
		}
		fmt.Printf("       %s\n", line)
	}
}

// printSkipped lists the services that are not instrumented, with the reason.
func (p *DotnetInstrumentationPlan) printSkipped() {
	for _, s := range p.Services {
		if !s.Instrumented {
			fmt.Printf("     Skipped: %s (%s)\n", s.Name, s.Note)
		}
	}
}

// relativeTo returns path relative to base, or path itself when that fails.
func relativeTo(base, path string) string {
	if rel, err := filepath.Rel(base, path); err == nil {
		return rel
	}
	return path
}

// dotnetLaunchCommand is the command that starts a service from its built
// library; library is empty when the build output cannot be predicted.
func dotnetLaunchCommand(projectDir, library string, s dotnet.Service) string {
	if library == "" {
		return "dotnet <build output>/" + s.AssemblyName + ".dll"
	}
	return "dotnet " + relativeTo(projectDir, library)
}

// dotnetSummaryFn is replaced in tests.
var dotnetSummaryFn = PrintProcessSummary

// Execute installs (or reuses) the instrumentation, stops the project's running
// processes, builds the services that need it and launches every instrumented
// service with the instrumentation active. A manual plan is not an error. The
// .NET follow-up is returned when part of the project is left to the user.
func (p *DotnetInstrumentationPlan) Execute() (installer.FollowUp, error) {
	if p.ManualReason != "" {
		p.printManualSteps(true)
		return otelguide.RuntimeFollowUp(otelguide.SlugDotnet), nil
	}

	// Ctrl+C cancels the download and the builds; the installer removes its
	// staging directory. The handler is released before launching, which does
	// not look at ctx, so that Ctrl+C is not swallowed there.
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	res, err := p.installer.Install(ctx)
	if err != nil {
		if ctx.Err() != nil {
			return installer.FollowUp{}, fmt.Errorf("interrupted: %w", ctx.Err())
		}
		display.PrintStatusLine("error", err.Error(), display.ColorError)
		return installer.FollowUp{}, fmt.Errorf("installing OpenTelemetry .NET instrumentation: %w", err)
	}

	if res.Reused {
		display.PrintStatusLine("ok", fmt.Sprintf("OpenTelemetry .NET instrumentation %s already installed (%s)", res.Version, res.Dir), display.ColorOK)
	} else {
		display.PrintStatusLine("ok", fmt.Sprintf("OpenTelemetry .NET instrumentation %s installed (%s)", res.Version, res.Dir), display.ColorOK)
	}

	if err := ctx.Err(); err != nil {
		return installer.FollowUp{}, fmt.Errorf("interrupted: %w", err)
	}
	stopped := len(p.Project.RunningProcessIDs) > 0
	stopDotNetProcesses(p.Project.RunningProcessIDs)
	buildErr := p.buildServices(ctx)
	interrupted := ctx.Err()
	stop()

	if buildErr != nil || interrupted != nil {
		if stopped {
			fmt.Println("  The processes stopped before the build stay stopped.")
		}
		if buildErr == nil {
			buildErr = interrupted
		}
		return installer.FollowUp{}, fmt.Errorf("interrupted: %w", buildErr)
	}
	if err := p.launchAndReport(); err != nil {
		return installer.FollowUp{}, err
	}
	if p.anySkipped() {
		return otelguide.RuntimeFollowUp(otelguide.SlugDotnet), nil
	}
	return installer.FollowUp{}, nil
}

// launchAndReport launches the services, prints the start-up result and the
// manual steps for services that are not instrumented automatically.
func (p *DotnetInstrumentationPlan) launchAndReport() error {
	procs, failedToStart := p.launchServices()
	started, _ := dotnetSummaryFn(procs, processSettleDelay)

	if p.anySkipped() {
		p.printManualSteps(false)
	}

	if len(started) == 0 {
		fmt.Println()
		fmt.Println("  No services are running — check the logs above for errors.")
		return fmt.Errorf("no services started — all processes failed to start: %w",
			&installer.InstallFailedError{Step: "dotnet-launch"})
	}
	if len(failedToStart) > 0 {
		logger.Debug("dotnet services failed to start", "services", failedToStart)
	}
	fmt.Println()
	fmt.Println("  Waiting for traffic — send requests to your services to generate traces and metrics.")
	return nil
}

// dotnetGenericManualReason is the reason of a plan in which every service was
// skipped; the services then give the reasons.
const dotnetGenericManualReason = "none of the services can be instrumented automatically"

// dotnetManualEnv is the exporter environment of an application that is
// instrumented by hand and sends to the local collector: the OTLP/HTTP
// endpoint and protocol, and delta metrics temporality, which the Dynatrace
// .NET walkthrough names. The OTEL_*_EXPORTER variables are left out: only the
// automatic instrumentation reads them, the SDK selects exporters in code. No
// token (the collector holds it) and no service name (the application sets it).
func dotnetManualEnv(collectorEndpoint string) map[string]string {
	return map[string]string{
		"OTEL_EXPORTER_OTLP_ENDPOINT":                       collectorEndpoint,
		"OTEL_EXPORTER_OTLP_PROTOCOL":                       "http/protobuf",
		"OTEL_EXPORTER_OTLP_METRICS_TEMPORALITY_PREFERENCE": "delta",
	}
}

func (p *DotnetInstrumentationPlan) anySkipped() bool {
	for _, s := range p.Services {
		if !s.Instrumented {
			return true
		}
	}
	return false
}

// printManualSteps prints why something is not instrumented automatically, the
// walkthrough link and the environment that points an application at the local
// collector. whole is true when nothing of the project is instrumented
// automatically. The environment carries no Dynatrace token.
func (p *DotnetInstrumentationPlan) printManualSteps(whole bool) {
	fmt.Println()
	switch {
	case !whole:
		fmt.Println("  These services can't be instrumented automatically:")
		p.printSkippedReasons()
	case p.ManualReason == dotnetGenericManualReason:
		fmt.Printf("  Project %s can't be instrumented automatically:\n", p.Project.Path)
		p.printSkippedReasons()
	default:
		fmt.Printf("  Project %s can't be instrumented automatically: %s.\n", p.Project.Path, p.ManualReason)
	}
	fmt.Println()
	fmt.Printf("  For manual instrumentation follow: %s\n", termLink("Instrument your .NET app", otelguide.RuntimeFollowUp(otelguide.SlugDotnet).URL))
	if len(p.ManualEnvVars) == 0 {
		return
	}
	fmt.Println()
	fmt.Printf("  To send telemetry through the local collector (%s), set these environment variables for your application:\n\n", p.CollectorEndpoint)
	for _, line := range environment.FormatEnvExportLines(p.ManualEnvVars) {
		fmt.Printf("    %s\n", line)
	}
}

// printSkippedReasons lists the services that are not instrumented with their reasons.
func (p *DotnetInstrumentationPlan) printSkippedReasons() {
	width := 0
	for _, s := range p.Services {
		if !s.Instrumented && len(s.Name) > width {
			width = len(s.Name)
		}
	}
	for _, s := range p.Services {
		if !s.Instrumented {
			fmt.Printf("    %-*s  %s\n", width, s.Name, s.Note)
		}
	}
}
