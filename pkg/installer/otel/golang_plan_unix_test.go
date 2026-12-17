//go:build !windows

package otel

import (
	"context"
	"errors"
	"syscall"
	"testing"

	"github.com/dynatrace-oss/dtwiz/pkg/installer"
	"github.com/dynatrace-oss/dtwiz/test/helpers"
)

func TestExecute_InterruptedBuildReturnsNoFollowUp(t *testing.T) {
	// Arrange
	newHarness(t)
	goBuildOtelcFn = func(ctx context.Context, _ *otelcTool, _, _ string, _ GoService, _ string) error {
		_ = syscall.Kill(syscall.Getpid(), syscall.SIGINT)
		<-ctx.Done()
		return ctx.Err()
	}
	plan, _ := newTwoServicePlan(t)

	// Act
	var followUp installer.FollowUp
	var err error
	helpers.CaptureStdout(t, func() { followUp, err = plan.Execute() })

	// Assert
	if !errors.Is(err, context.Canceled) {
		t.Errorf("Execute() error = %v, want an interruption", err)
	}
	if !followUp.IsZero() {
		t.Errorf("follow-up = %+v after an interruption, want zero", followUp)
	}
}
