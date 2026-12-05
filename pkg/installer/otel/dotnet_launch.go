package otel

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/dynatrace-oss/dtwiz/pkg/installer/otel/dotnet"
	"github.com/dynatrace-oss/dtwiz/pkg/installer/otel/environment"
	"github.com/dynatrace-oss/dtwiz/pkg/logger"
)

// Seams replaced in tests.
var (
	dotnetLaunchFn = launchDotnetService
	dotnetLogDirFn = dotnet.DefaultLogDir

	dotnetRecordPathFn = dotnet.DefaultRecordPath
	dotnetStartTimeFn  = dotnet.ProcessStartTime

	dotnetPortFreeFn = dotnet.PortFree
	dotnetFreePortFn = dotnet.FreePort
)

// listenEnvKeys are the variables that set the addresses an ASP.NET Core
// application listens on; one the user has set is left alone.
var listenEnvKeys = []string{"ASPNETCORE_URLS", "ASPNETCORE_HTTP_PORTS", "ASPNETCORE_HTTPS_PORTS", "DOTNET_URLS"}

// withoutListenEnv returns env without the listen variables and the names of
// those it removed.
func withoutListenEnv(env []string) (out []string, removed []string) {
	out = make([]string, 0, len(env))
	for _, kv := range env {
		key, _, _ := strings.Cut(kv, "=")
		if isListenEnvKey(key) {
			removed = append(removed, key)
			continue
		}
		out = append(out, kv)
	}
	return out, removed
}

func isListenEnvKey(key string) bool {
	for _, k := range listenEnvKeys {
		if strings.EqualFold(key, k) {
			return true
		}
	}
	return false
}

// withListenURL gives a service its own address. Without launchSettings.json
// every ASP.NET Core service would listen on port 5000 and all but one would
// fail, so the service gets the HTTP address of its launch profile, or a free
// port when it has none or the port is taken (by another service of this run
// or by something else on the machine). used holds the ports handed out.
func withListenURL(env []string, s DotnetServicePlan, used map[int]bool) []string {
	for _, kv := range env {
		key, _, _ := strings.Cut(kv, "=")
		if isListenEnvKey(key) {
			return env
		}
	}
	address := dotnet.LaunchSettingsHTTPURL(s.Dir)
	port := dotnet.URLPort(address)
	if port == 0 || used[port] || !dotnetPortFreeFn(port) {
		free, err := dotnetFreePortFn()
		if err != nil {
			logger.Debug("no free port for dotnet service", "service", s.Name, "err", err)
			return env
		}
		if port != 0 {
			fmt.Printf("  %s: port %d is taken, using %d\n", s.Name, port, free)
		}
		port = free
		address = fmt.Sprintf("http://localhost:%d", port)
	}
	used[port] = true
	return append(env, "ASPNETCORE_URLS="+address)
}

// launchServices starts every instrumented service whose build did not fail,
// whether or not it was running before. A service that cannot be started is
// reported and does not stop the others. It returns the started processes and
// the names of the services that could not be started.
func (p *DotnetInstrumentationPlan) launchServices() (procs []*ManagedProcess, failed []string) {
	logDir, err := dotnetLogDirFn()
	if err != nil {
		fmt.Printf("  Cannot start services: %v\n", err)
		return nil, p.launchableNames()
	}
	fmt.Println()
	usedPorts := map[int]bool{}
	// One address set in the user's environment suits a single service; for
	// several it would make all of them listen on the same port.
	parent := os.Environ()
	if len(p.launchableNames()) > 1 {
		var removed []string
		parent, removed = withoutListenEnv(parent)
		logger.Debug("ignoring listen variables of the environment", "variables", removed)
	}
	for _, s := range p.Services {
		if !s.Instrumented || s.BuildFailed {
			continue
		}
		env := environment.LaunchServiceEnv(parent, p.EnvVars, s.ServiceName)
		env = withListenURL(env, s, usedPorts)
		mp, err := dotnetLaunchFn(s, env, logDir)
		if err != nil {
			fmt.Printf("  Failed to start %s: %v\n", s.Name, err)
			failed = append(failed, s.Name)
			continue
		}
		procs = append(procs, mp)
		recordLaunchedService(s, mp)
	}
	return procs, failed
}

// recordLaunchedService writes the started service to dtwiz's record so that
// `dtwiz uninstall otel` can tell it from processes the user started. The
// record is a lookup aid: a failure is logged and never fails the launch.
func recordLaunchedService(s DotnetServicePlan, mp *ManagedProcess) {
	path, err := dotnetRecordPathFn()
	if err != nil {
		logger.Debug("cannot record launched dotnet service", "service", s.Name, "err", err)
		return
	}
	started, err := dotnetStartTimeFn(mp.PID)
	if err != nil {
		// Recorded without a start time: uninstall will not stop it, and will say so.
		logger.Debug("start time of launched dotnet service unknown", "service", s.Name, "pid", mp.PID, "err", err)
	}
	library := s.Build.Library
	if library != "" && !filepath.IsAbs(library) {
		library = filepath.Join(s.Dir, library)
	}
	rec := dotnet.ServiceRecord{Name: s.Name, Dir: s.Dir, Library: library, PID: mp.PID, Started: started}
	if err := dotnet.AddRecord(path, rec); err != nil {
		logger.Debug("cannot record launched dotnet service", "service", s.Name, "path", path, "err", err)
	}
}

func (p *DotnetInstrumentationPlan) launchableNames() []string {
	var names []string
	for _, s := range p.Services {
		if s.Instrumented && !s.BuildFailed {
			names = append(names, s.Name)
		}
	}
	return names
}

// dotnetLaunchCmd builds the command that starts a service: `dotnet <library>`
// from the service's own project directory (ASP.NET Core takes its content root
// from the working directory), with env as the whole environment.
func dotnetLaunchCmd(s DotnetServicePlan, env []string) (*exec.Cmd, error) {
	if s.Build.Library == "" {
		return nil, errors.New("the built library of the service is unknown; build the project and run again")
	}
	library := s.Build.Library
	if !filepath.IsAbs(library) {
		library = filepath.Join(s.Dir, library)
	}
	cmd := exec.Command("dotnet", library)
	cmd.Dir = s.Dir
	cmd.Env = env
	return cmd, nil
}

// launchDotnetService starts one service with its output in the log directory.
func launchDotnetService(s DotnetServicePlan, env []string, logDir string) (*ManagedProcess, error) {
	cmd, err := dotnetLaunchCmd(s, env)
	if err != nil {
		return nil, err
	}
	logFile, logPath, err := dotnet.OpenLog(logDir, s.Name)
	if err != nil {
		return nil, err
	}
	logger.Debug("launching dotnet service", "service", s.Name, "library", cmd.Args[1], "dir", cmd.Dir, "log", logPath)
	mp, err := StartManagedProcess(s.Name, logPath, "", cmd, logFile)
	if err != nil {
		return nil, err
	}
	return mp, nil
}
