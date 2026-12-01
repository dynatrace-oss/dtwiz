package otel

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"

	"github.com/dynatrace-oss/dtwiz/pkg/installer/otel/dotnet"
	"github.com/dynatrace-oss/dtwiz/pkg/logger"
)

// Seams replaced in tests.
var (
	dotnetLaunchFn = launchDotnetService
	dotnetLogDirFn = dotnet.DefaultLogDir
)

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
	for _, s := range p.Services {
		if !s.Instrumented || s.BuildFailed {
			continue
		}
		env := dotnetServiceEnv(os.Environ(), p.EnvVars, s.ServiceName)
		mp, err := dotnetLaunchFn(s, env, logDir)
		if err != nil {
			fmt.Printf("  Failed to start %s: %v\n", s.Name, err)
			failed = append(failed, s.Name)
			continue
		}
		procs = append(procs, mp)
	}
	return procs, failed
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
