//go:build !windows

package otel

import (
	"os/exec"

	"github.com/dynatrace-oss/dtwiz/pkg/installer/otel/dotnet"
	"github.com/dynatrace-oss/dtwiz/pkg/logger"
)

// listParentPIDs returns the parent process ID of every process.
func listParentPIDs() map[int]int {
	out, err := exec.Command("ps", "ax", "-o", "pid=,ppid=").Output()
	if err != nil {
		logger.Debug("ps parent listing failed", "err", err)
		return nil
	}
	return dotnet.ParseParentPIDs(string(out))
}
