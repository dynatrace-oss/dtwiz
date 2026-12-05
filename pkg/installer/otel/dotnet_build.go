package otel

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"

	"github.com/dynatrace-oss/dtwiz/pkg/installer/otel/dotnet"
	"github.com/dynatrace-oss/dtwiz/pkg/logger"
)

// dotnetBuildRunnerFn runs `dotnet`; replaced in tests.
var dotnetBuildRunnerFn dotnet.BuildRunner = runDotnetCommand

// runDotnetCommand runs dotnet in dir with exactly env as its environment.
func runDotnetCommand(ctx context.Context, dir string, env []string, args ...string) (string, error) {
	cmd := exec.CommandContext(ctx, "dotnet", args...)
	cmd.Dir = dir
	cmd.Env = env
	out, err := cmd.CombinedOutput()
	return string(out), err
}

// buildServices builds the instrumented services that need a build, one after
// the other, without the instrumentation environment. A failed build is
// reported and marks the service as not to be launched; the other services
// are still built. It returns early with the context's error when interrupted.
func (p *DotnetInstrumentationPlan) buildServices(ctx context.Context) error {
	for i := range p.Services {
		s := &p.Services[i]
		if !s.Instrumented || !s.Build.NeedsBuild() {
			continue
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		fmt.Printf("  Building %s...\n", s.Name)
		logger.Debug("building dotnet service", "service", s.Name, "project", s.ProjectFile)
		lib, err := dotnet.Build(ctx, dotnetBuildRunnerFn, s.Service, os.Environ())
		if err != nil {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			s.BuildFailed = true
			logger.Debug("dotnet build failed", "service", s.Name, "error", err)
			reportDotnetBuildFailure(err)
			continue
		}
		logger.Debug("dotnet build succeeded", "service", s.Name, "library", lib)
		s.Build = dotnet.BuildInfo{Library: lib, Existing: true}
		s.LaunchCommand = dotnetLaunchCommand(p.Project.Path, lib, s.Service)
	}
	return nil
}

func reportDotnetBuildFailure(err error) {
	var be *dotnet.BuildError
	if errors.As(err, &be) {
		fmt.Printf("  Build of %s failed: %v\n", be.Service, be.Err)
		if be.Output != "" {
			fmt.Printf("%s\n", indentLines(be.Output, "    "))
		}
		fmt.Printf("  %s is not launched.\n", be.Service)
		return
	}
	fmt.Printf("  Build failed: %v\n", err)
}

func indentLines(s, prefix string) string {
	return prefix + strings.ReplaceAll(s, "\n", "\n"+prefix)
}
