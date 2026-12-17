//go:build !windows

package otel

import (
	"context"
	"errors"
	"strings"
	"syscall"
	"testing"

	"github.com/dynatrace-oss/dtwiz/pkg/installer/otel/dotnet"
)

func TestDotnetPlanExecute_InterruptedDuringBuildLaunchesNothing(t *testing.T) {
	// Arrange
	ex := stubDotnetExecution(t)
	dotnetBuildRunnerFn = func(ctx context.Context, _ string, _ []string, args ...string) (string, error) {
		if len(args) > 0 && args[0] == "msbuild" {
			return "", nil
		}
		_ = syscall.Kill(syscall.Getpid(), syscall.SIGINT)
		<-ctx.Done()
		return "", ctx.Err()
	}
	plan, _ := newExecutePlan(t, map[string]string{"Api/Api.csproj": dotNetWebNet10},
		&fakeDotnetInstaller{result: dotnet.Result{Dir: "/d", Version: "1.20.0"}})
	plan.Project.RunningProcessIDs = []int{4242}

	// Act
	var err error
	out := captureAll(t, func() { _, err = plan.Execute() })

	// Assert
	if !errors.Is(err, context.Canceled) {
		t.Errorf("Execute() error = %v, want an interruption", err)
	}
	if strings.Contains(strings.Join(ex.trace, " "), "launch") {
		t.Errorf("nothing may be launched after an interruption: %v", ex.trace)
	}
	if !strings.Contains(out, "stopped before the build stay stopped") {
		t.Errorf("the user should be told the stopped processes stay stopped:\n%s", out)
	}
}
